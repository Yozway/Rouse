package dev.rouse.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.RemoteInput
import dev.rouse.core.mobile.Mobile
import dev.rouse.core.mobile.Platform
import kotlinx.coroutines.flow.MutableStateFlow
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Foreground service that runs the Go core (Hub and/or agent) and implements
 * the Platform callbacks Go needs: prompts, screen sharing, input, battery, Wi-Fi binding.
 */
class RouseService : Service(), Platform {
    companion object {
        const val CH_STATUS = "status"
        const val CH_SESSION = "session"
        const val CH_PROMPT = "prompt"
        const val NOTE_ID = 1
        const val EXTRA_MODE = "mode"

        /** Live state for the UI. */
        val link = MutableStateFlow("stopped")
        val sessions = MutableStateFlow<List<JSONObject>>(emptyList())
        val messages = MutableStateFlow<List<Pair<String, String>>>(emptyList())
        @Volatile var instance: RouseService? = null

        fun start(ctx: Context, mode: String = "") {
            val i = Intent(ctx, RouseService::class.java).putExtra(EXTRA_MODE, mode)
            ctx.startForegroundService(i)
        }
        fun stop(ctx: Context) { ctx.stopService(Intent(ctx, RouseService::class.java)) }
        fun dataDir(ctx: Context) = ctx.filesDir.resolve("rouse").absolutePath
    }

    private val main = Handler(Looper.getMainLooper())
    private var wake: PowerManager.WakeLock? = null
    private var wifiLock: android.net.wifi.WifiManager.WifiLock? = null
    @Volatile private var capture: ScreenCapture? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        instance = this
        channels()
        startAsForeground(false)
        // A Hub must keep answering while the screen is off.
        wake = (getSystemService(POWER_SERVICE) as PowerManager).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "rouse:core").apply { setReferenceCounted(false); acquire() }
        @Suppress("DEPRECATION")
        wifiLock = (applicationContext.getSystemService(WIFI_SERVICE) as android.net.wifi.WifiManager)
            .createWifiLock(android.net.wifi.WifiManager.WIFI_MODE_FULL_HIGH_PERF, "rouse:wifi").apply { setReferenceCounted(false); acquire() }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val mode = intent?.getStringExtra(EXTRA_MODE) ?: ""
        Thread {
            val err = Mobile.start(dataDir(this), mode, this)
            if (err.isNotEmpty()) {
                Log.w("Rouse", "start failed: $err")
                link.value = "error: $err"
            } else if (link.value == "stopped") link.value = "connecting"
            updateNote()
        }.start()
        return START_STICKY
    }

    override fun onDestroy() {
        Mobile.stop()
        capture?.stop()
        wake?.release(); wifiLock?.release()
        link.value = "stopped"
        instance = null
        super.onDestroy()
    }

    // ---------- notifications ----------

    private fun channels() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CH_STATUS, "Rouse is running", NotificationManager.IMPORTANCE_MIN).apply { setShowBadge(false) })
        nm.createNotificationChannel(NotificationChannel(CH_SESSION, "Someone is connected", NotificationManager.IMPORTANCE_HIGH))
        nm.createNotificationChannel(NotificationChannel(CH_PROMPT, "Requests and messages", NotificationManager.IMPORTANCE_HIGH))
    }

    private fun openApp(): PendingIntent = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)

    private fun buildNote(): Notification {
        val s = sessions.value
        return if (s.isEmpty()) {
            val st = runCatching { JSONObject(Mobile.status()) }.getOrNull()
            val n = st?.optInt("devices", 0) ?: 0
            val text = when (st?.optString("mode")) { "hub" -> "Hub · $n devices"; "peer" -> "$n devices · control only when you allow it"; else -> null } ?: "Ready to be controlled when you allow it"
            NotificationCompat.Builder(this, CH_STATUS).setSmallIcon(R.drawable.ic_stat).setContentTitle("Rouse is running").setContentText(text)
                .setOngoing(true).setSilent(true).setContentIntent(openApp()).build()
        } else {
            val who = s.joinToString { it.optString("user") + " (" + kindLabel(it.optString("kind")) + ")" }
            NotificationCompat.Builder(this, CH_SESSION).setSmallIcon(R.drawable.ic_stat).setContentTitle("🔴 Someone is connected to this phone").setContentText(who)
                .setOngoing(true).setColor(0xFFFF5E7E.toInt()).setColorized(true).setContentIntent(openApp())
                .addAction(0, "Stop", ActionReceiver.intent(this, ActionReceiver.END_ALL)).build()
        }
    }

    private fun startAsForeground(projection: Boolean) {
        val type = if (Build.VERSION.SDK_INT >= 34) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE or (if (projection) ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION else 0)
        } else if (projection && Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION else 0
        if (Build.VERSION.SDK_INT >= 29) startForeground(NOTE_ID, buildNote(), type) else startForeground(NOTE_ID, buildNote())
    }

    fun updateNote() = main.post { getSystemService(NotificationManager::class.java).notify(NOTE_ID, buildNote()) }

    private fun kindLabel(k: String) = when (k) { "desktop" -> "screen"; "terminal" -> "terminal"; "files" -> "files"; else -> k }

    // ---------- Platform: prompts ----------

    override fun consent(user: String, kind: String): Boolean {
        val latch = CountDownLatch(1)
        val answer = AtomicBoolean(false)
        ConsentActivity.pending = ConsentActivity.Request(user, kindLabel(kind), latch, answer)
        val full = PendingIntent.getActivity(this, 2, Intent(this, ConsentActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE)
        val note = NotificationCompat.Builder(this, CH_PROMPT).setSmallIcon(R.drawable.ic_stat)
            .setContentTitle("$user wants to use this phone").setContentText("Allow ${kindLabel(kind)} access? It's refused in 30 seconds.")
            .setPriority(NotificationCompat.PRIORITY_MAX).setCategory(NotificationCompat.CATEGORY_CALL)
            .setFullScreenIntent(full, true).setContentIntent(full).setAutoCancel(true).setTimeoutAfter(30_000)
            .addAction(0, "Deny", ActionReceiver.intent(this, ActionReceiver.DENY))
            .addAction(0, "Allow", ActionReceiver.intent(this, ActionReceiver.ALLOW)).build()
        getSystemService(NotificationManager::class.java).notify(3, note)
        val ok = latch.await(30, TimeUnit.SECONDS) && answer.get()
        getSystemService(NotificationManager::class.java).cancel(3)
        ConsentActivity.pending = null
        return ok
    }

    override fun message(from: String, text: String) {
        messages.value = messages.value + (from to text)
        val reply = RemoteInput.Builder(ActionReceiver.KEY_REPLY).setLabel("Reply").build()
        val action = NotificationCompat.Action.Builder(0, "Reply", ActionReceiver.intent(this, ActionReceiver.REPLY, mutable = true)).addRemoteInput(reply).build()
        val n = NotificationCompat.Builder(this, CH_PROMPT).setSmallIcon(R.drawable.ic_stat).setContentTitle("Message from $from").setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text)).setAutoCancel(true).setContentIntent(openApp()).addAction(action).build()
        getSystemService(NotificationManager::class.java).notify(4, n)
    }

    override fun indicator(sessionsJSON: String) {
        val arr = runCatching { JSONArray(sessionsJSON) }.getOrElse { JSONArray() }
        sessions.value = (0 until arr.length()).map { arr.getJSONObject(it) }
        updateNote()
    }

    override fun lock(): Boolean = RouseAccessibility.instance?.lockScreen() ?: false

    override fun onState(state: String, detail: String) {
        link.value = state
        updateNote()
    }

    // ---------- Platform: screen + input ----------

    override fun screenStatus(): String {
        if (RouseAccessibility.instance == null) return "Remote control isn't set up on this phone yet. Open Rouse on the phone → Privacy & control → Set up remote control."
        return ""
    }

    override fun startScreen(maxW: Long, kbps: Long, fps: Long): String {
        val res = ProjectionActivity.request(this) ?: return "Nobody tapped \"Start now\" on the phone, so the screen wasn't shared."
        main.post { startAsForeground(true) }
        Thread.sleep(150) // Android 14 needs the mediaProjection FGS type before getMediaProjection()
        return try {
            val c = ScreenCapture(this, res.first, res.second, maxW.toInt(), kbps.toInt(), fps.toInt()) { au, key -> Mobile.pushFrame(au, key) }
            c.start()
            capture = c
            ""
        } catch (e: Exception) {
            Log.w("Rouse", "capture", e)
            "Couldn't start screen sharing: ${e.message}"
        }
    }

    override fun stopScreen() {
        capture?.stop(); capture = null
        main.post { startAsForeground(false) }
    }

    override fun requestKeyframe() { capture?.keyframe() }

    override fun screenSize(): String {
        val c = capture
        if (c != null) return "${c.width},${c.height}"
        val m = resources.displayMetrics
        val (w, h) = ScreenCapture.scaled(m.widthPixels, m.heightPixels, 1280)
        return "$w,$h"
    }

    private fun toScreen(x: Long, y: Long): Pair<Float, Float> {
        val m = resources.displayMetrics
        val c = capture
        val (w, h) = if (c != null) c.width to c.height else m.widthPixels to m.heightPixels
        return x.toFloat() * m.widthPixels / w to y.toFloat() * m.heightPixels / h
    }

    override fun tap(x: Long, y: Long) { val (a, b) = toScreen(x, y); RouseAccessibility.instance?.tap(a, b) }
    override fun longPress(x: Long, y: Long) { val (a, b) = toScreen(x, y); RouseAccessibility.instance?.longPress(a, b) }
    override fun swipe(x1: Long, y1: Long, x2: Long, y2: Long, ms: Long) {
        val (a, b) = toScreen(x1, y1); val (c, d) = toScreen(x2, y2)
        RouseAccessibility.instance?.swipe(a, b, c, d, ms)
    }
    override fun global(action: String) { RouseAccessibility.instance?.global(action) }
    override fun text(s: String) { RouseAccessibility.instance?.typeText(s) }
    override fun key(code: String) { RouseAccessibility.instance?.key(code) }

    override fun getClipboard(): String {
        var out = ""
        val latch = CountDownLatch(1)
        main.post {
            out = runCatching { (getSystemService(CLIPBOARD_SERVICE) as ClipboardManager).primaryClip?.getItemAt(0)?.coerceToText(this)?.toString() }.getOrNull() ?: ""
            latch.countDown()
        }
        latch.await(1, TimeUnit.SECONDS)
        return out
    }
    override fun setClipboard(s: String) {
        main.post { (getSystemService(CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("Rouse", s)) }
    }

    // ---------- Platform: device info ----------

    override fun battery(): String {
        val bm = getSystemService(BATTERY_SERVICE) as BatteryManager
        val i = registerReceiver(null, android.content.IntentFilter(Intent.ACTION_BATTERY_CHANGED)) ?: return ""
        val pct = bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY)
        val st = i.getIntExtra(BatteryManager.EXTRA_STATUS, -1)
        val temp = i.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, Int.MIN_VALUE)
        return JSONObject().put("pct", pct).put("charging", st == BatteryManager.BATTERY_STATUS_CHARGING || st == BatteryManager.BATTERY_STATUS_FULL)
            .apply { if (temp != Int.MIN_VALUE) put("tempC", temp / 10.0) }.toString()
    }

    override fun deviceInfo(): String = JSONObject()
        .put("model", Build.MODEL).put("manufacturer", Build.MANUFACTURER.replaceFirstChar { it.uppercase() })
        .put("android", Build.VERSION.RELEASE).put("Security patch", Build.VERSION.SECURITY_PATCH).toString()

    override fun bindToWifi(fd: Long): Boolean {
        val cm = getSystemService(ConnectivityManager::class.java)
        val wifi = cm.allNetworks.firstOrNull { cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true }
            ?: cm.allNetworks.firstOrNull { cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true }
            ?: return false
        return try {
            ParcelFileDescriptor.fromFd(fd.toInt()).use { pfd -> wifi.bindSocket(pfd.fileDescriptor) }
            true
        } catch (e: Exception) { Log.w("Rouse", "bindSocket", e); false }
    }
}
