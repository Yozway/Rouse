package dev.rouse.app

import android.Manifest
import android.annotation.SuppressLint
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.PowerManager
import android.provider.Settings
import android.webkit.JavascriptInterface
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import dev.rouse.core.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.NetworkInterface

class MainActivity : ComponentActivity() {
    private val deepLink = mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        deepLink.value = intent?.dataString
        val prefs = Prefs(this)
        if (prefs.configured) RouseService.start(this)
        setContent { RouseTheme { Surface(color = Tokens.bg, modifier = Modifier.fillMaxSize()) { App(prefs, deepLink) } } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        deepLink.value = intent.dataString
    }
}

private enum class Screen { Welcome, Role, Checklist, Join, Pair, Home, Dashboard, Privacy }

@Composable
private fun App(prefs: Prefs, deepLink: MutableState<String?>) {
    val ctx = LocalContext.current
    var screen by remember { mutableStateOf(if (prefs.configured) Screen.Home else Screen.Welcome) }
    // "peer" (no Hub, the default), "hub" (older setup) or "agent" (joins a Hub).
    var mode by remember { mutableStateOf(prefs.mode.ifEmpty { "peer" }) }
    // A rouse://enroll link always goes to Join.
    LaunchedEffect(deepLink.value) { if (deepLink.value?.startsWith("rouse://enroll") == true && !prefs.configured) { mode = "agent"; screen = Screen.Join } }
    BackHandler(enabled = screen != Screen.Home && screen != Screen.Welcome) {
        screen = when (screen) { Screen.Role -> Screen.Welcome; Screen.Checklist, Screen.Join -> if (prefs.configured) Screen.Home else Screen.Role; else -> Screen.Home }
    }
    when (screen) {
        Screen.Welcome -> Welcome { screen = Screen.Role }
        Screen.Role -> Role { mode = it; screen = Screen.Checklist }
        Screen.Checklist -> Checklist(mode == "hub", onDone = {
            when {
                prefs.configured -> screen = Screen.Home
                mode == "agent" -> screen = Screen.Join
                else -> {
                    prefs.mode = mode; prefs.configured = true
                    RouseService.start(ctx, mode)
                    screen = if (mode == "hub") Screen.Pair else Screen.Home
                }
            }
        })
        Screen.Join -> Join(deepLink.value) { prefs.mode = "agent"; prefs.configured = true; screen = Screen.Home }
        Screen.Pair -> PairScreen { screen = Screen.Home }
        Screen.Home -> Home(prefs, go = { screen = it })
        Screen.Dashboard -> Dashboard { screen = Screen.Home }
        Screen.Privacy -> Privacy { screen = Screen.Home }
    }
}

@Composable
private fun Page(title: String? = null, onBack: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().systemBarsPadding().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        if (title != null) Row(verticalAlignment = Alignment.CenterVertically) {
            if (onBack != null) IconButton(onClick = onBack) { Icon(Icons.Outlined.ArrowBack, "Back", tint = Tokens.text1) }
            Text(title, style = MaterialTheme.typography.headlineMedium, color = Tokens.text1)
        }
        content()
    }
}

@Composable
private fun Welcome(next: () -> Unit) {
    Column(Modifier.fillMaxSize().systemBarsPadding().padding(24.dp), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(96.dp).background(Tokens.surface1, androidx.compose.foundation.shape.RoundedCornerShape(24.dp)), contentAlignment = Alignment.Center) {
            Icon(Icons.Outlined.WbTwilight, null, tint = Tokens.brand, modifier = Modifier.size(56.dp))
        }
        Spacer(Modifier.height(24.dp))
        Text("Rouse", style = MaterialTheme.typography.headlineMedium, color = Tokens.text1)
        Text("Wake, watch, and take control.", color = Tokens.text2)
        Spacer(Modifier.height(16.dp))
        Text("See, wake and control your devices from this phone, and control this phone from them. Everything goes through your Tailscale account.", color = Tokens.text2, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        Spacer(Modifier.height(40.dp))
        GradientButton("Get started", Modifier.fillMaxWidth(), onClick = next)
    }
}

@Composable
private fun Role(pick: (String) -> Unit) {
    Page("How do you use Rouse?") {
        RoleCard(Icons.Outlined.Smartphone, "Use Rouse on this phone", "No Hub and no password. Your devices find each other through your Tailscale account. Nothing needs to stay on all the time.", recommended = true) { pick("peer") }
        Text("Older setups", color = Tokens.text3, style = MaterialTheme.typography.bodyMedium)
        RoleCard(Icons.Outlined.Home, "Make this phone a Hub", "Only if you already run Rouse with a Hub and passwords. The Hub must stay on.", recommended = false) { pick("hub") }
        RoleCard(Icons.Outlined.QrCode, "Join a Rouse Hub", "Scan the code from a Hub's \"Add device\" page.", recommended = false) { pick("agent") }
    }
}

@Composable
private fun RoleCard(icon: ImageVector, title: String, desc: String, recommended: Boolean, onClick: () -> Unit) {
    Card(Modifier.clickable(onClick = onClick)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(icon, null, tint = Tokens.brand, modifier = Modifier.size(32.dp))
            Spacer(Modifier.width(16.dp))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(title, style = MaterialTheme.typography.titleMedium, color = Tokens.text1)
                    if (recommended) { Spacer(Modifier.width(8.dp)); Text("Recommended", color = Tokens.brand, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodyMedium) }
                }
                Text(desc, color = Tokens.text2, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

// ---------------- checklist ----------------

private data class Check(val title: String, val detail: String, val ok: Boolean, val required: Boolean, val fixLabel: String?, val fix: (() -> Unit)?)

private fun tailscaleIP(): String? = runCatching {
    NetworkInterface.getNetworkInterfaces().toList().flatMap { it.inetAddresses.toList() }
        .map { it.hostAddress ?: "" }.firstOrNull { a -> a.startsWith("100.") && a.split(".").getOrNull(1)?.toIntOrNull()?.let { it in 64..127 } == true }
}.getOrNull()

private fun wifiConnected(ctx: Context): Boolean {
    val cm = ctx.getSystemService(ConnectivityManager::class.java)
    return cm.allNetworks.any { cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true }
}

private fun accessibilityOn(ctx: Context): Boolean {
    val want = ComponentName(ctx, RouseAccessibility::class.java).flattenToString()
    val list = Settings.Secure.getString(ctx.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES) ?: ""
    return list.split(':').any { it.equals(want, ignoreCase = true) }
}

private fun oemGuide(): String? {
    val m = Build.MANUFACTURER.lowercase()
    val slug = listOf("xiaomi", "samsung", "huawei", "oneplus", "oppo", "vivo", "realme", "asus", "sony", "nokia", "meizu", "lenovo", "motorola").firstOrNull { m.contains(it) }
    return slug?.let { "https://dontkillmyapp.com/$it" }
}

@SuppressLint("BatteryLife")
@Composable
private fun Checklist(hub: Boolean, onDone: () -> Unit) {
    val ctx = LocalContext.current
    var tick by remember { mutableIntStateOf(0) }
    LaunchedEffect(Unit) { while (true) { delay(1500); tick++ } }
    val notifLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { tick++ }
    val pm = ctx.getSystemService(PowerManager::class.java)
    val checks = remember(tick) {
        val ts = tailscaleIP()
        buildList {
            val notif = Build.VERSION.SDK_INT < 33 || ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            add(Check("Notifications allowed", "So you see who's connected and can answer requests.", notif, true, "Allow") { if (Build.VERSION.SDK_INT >= 33) notifLauncher.launch(Manifest.permission.POST_NOTIFICATIONS) })
            add(Check("Battery: don't optimize", "Stops Android from pausing Rouse in the background.", pm.isIgnoringBatteryOptimizations(ctx.packageName), true, "Fix") {
                ctx.startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + ctx.packageName)))
            })
            add(Check("Connected to Wi-Fi", if (hub) "The Hub needs Wi-Fi to wake computers on your home network." else "Needed to wake other devices from this phone.", wifiConnected(ctx), hub, "Open Wi-Fi") { ctx.startActivity(Intent(Settings.ACTION_WIFI_SETTINGS)) })
            add(Check("Tailscale connected", ts?.let { "This phone is reachable at $it." } ?: "Lets your devices reach each other from anywhere, privately.", ts != null, true, "Get Tailscale") {
                val i = ctx.packageManager.getLaunchIntentForPackage("com.tailscale.ipn")
                ctx.startActivity(i ?: Intent(Intent.ACTION_VIEW, Uri.parse("https://play.google.com/store/apps/details?id=com.tailscale.ipn")))
            })
            add(Check("Remote control of this phone (optional)", "Lets you tap and type on this phone from your other devices.", accessibilityOn(ctx), false, "Set up") { ctx.startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)) })
            if (Build.VERSION.SDK_INT >= 30) add(Check("Files access (optional)", "Lets you browse this phone's files from the dashboard.", Environment.isExternalStorageManager(), false, "Allow") {
                ctx.startActivity(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:" + ctx.packageName)))
            })
            oemGuide()?.let { url -> add(Check("${Build.MANUFACTURER} battery settings", "This brand is known to stop background apps. Follow the steps for your phone.", false, false, "Show steps") { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }) }
        }
    }
    Page("Get this phone ready") {
        Text("Each row turns green when it's done. Rouse checks again automatically.", color = Tokens.text2)
        Card {
            checks.forEachIndexed { i, c ->
                if (i > 0) HorizontalDivider(color = Tokens.border, modifier = Modifier.padding(vertical = 8.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(if (c.ok) Icons.Outlined.CheckCircle else if (c.required) Icons.Outlined.ErrorOutline else Icons.Outlined.RadioButtonUnchecked, null,
                        tint = if (c.ok) Tokens.online else if (c.required) Tokens.waking else Tokens.text3)
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(c.title, color = Tokens.text1, fontWeight = FontWeight.Medium)
                        Text(c.detail, color = Tokens.text2, style = MaterialTheme.typography.bodyMedium)
                    }
                    if (!c.ok && c.fix != null) TextButton(onClick = c.fix) { Text(c.fixLabel ?: "Fix", color = Tokens.brand) }
                }
            }
        }
        val ready = checks.filter { it.required }.all { it.ok }
        GradientButton("Continue", Modifier.fillMaxWidth(), enabled = ready, onClick = onDone)
        if (!ready) TextButton(onClick = onDone, modifier = Modifier.align(Alignment.CenterHorizontally)) { Text("Skip for now", color = Tokens.text2) }
    }
}

// ---------------- join (agent) ----------------

@Composable
private fun Join(link: String?, done: () -> Unit) {
    val ctx = LocalContext.current
    var hubUrl by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var err by remember { mutableStateOf<String?>(null) }
    fun apply(l: String?) {
        val j = l?.let { Mobile.parseEnrollLink(it) }?.takeIf { it.isNotEmpty() }?.let { JSONObject(it) } ?: return
        hubUrl = j.optString("hub"); code = j.optString("code")
    }
    LaunchedEffect(link) { apply(link) }
    val scan = rememberLauncherForActivityResult(ScanContract()) { r -> r.contents?.let { apply(it); if (code.isEmpty()) err = "That QR code isn't a Rouse code." } }
    var joining by remember { mutableStateOf(false) }
    LaunchedEffect(joining) {
        if (!joining) return@LaunchedEffect
        busy = true; err = null
        val e = withContext(Dispatchers.IO) { Mobile.enroll(RouseService.dataDir(ctx), hubUrl.trim(), code.trim()) }
        busy = false; joining = false
        if (e.isEmpty()) { RouseService.start(ctx, "agent"); done() } else err = e
    }
    Page("Join your Hub") {
        Text("On your Hub's dashboard, choose Add device → Android, then scan the code it shows.", color = Tokens.text2)
        GradientButton("Scan code", Modifier.fillMaxWidth()) { scan.launch(ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setPrompt("Scan the code from Add device").setBeepEnabled(false).setOrientationLocked(false)) }
        Text("Or type it in", color = Tokens.text2, fontWeight = FontWeight.Medium)
        OutlinedTextField(hubUrl, { hubUrl = it }, label = { Text("Hub address") }, placeholder = { Text("http://old-phone:8765") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(code, { code = it.uppercase() }, label = { Text("Code") }, placeholder = { Text("XXXX-XXXX-XX") }, singleLine = true, modifier = Modifier.fillMaxWidth())
        err?.let { Text(it, color = Tokens.danger) }
        GradientButton(if (busy) "Joining…" else "Join", Modifier.fillMaxWidth(), enabled = !busy && hubUrl.isNotBlank() && code.length >= 10) { joining = true }
    }
}

// ---------------- pair first browser (hub) ----------------

private fun status(): JSONObject = runCatching { JSONObject(Mobile.status()) }.getOrElse { JSONObject() }

@Composable
private fun PairScreen(done: () -> Unit) {
    val ctx = LocalContext.current
    var st by remember { mutableStateOf(JSONObject()) }
    LaunchedEffect(Unit) { while (true) { st = withContext(Dispatchers.IO) { status() }; delay(1500) } }
    val code = st.optString("setupCode")
    val base = st.optString("dashboard").trimEnd('/')
    Page("Create your account") {
        if (!st.optBoolean("running")) { Row(verticalAlignment = Alignment.CenterVertically) { CircularProgressIndicator(color = Tokens.brand); Spacer(Modifier.width(12.dp)); Text("Starting the Hub…", color = Tokens.text2) } }
        else if (code.isEmpty()) {
            Text("You're all set. Your account is ready.", color = Tokens.text1)
            GradientButton("Go to home", Modifier.fillMaxWidth(), onClick = done)
        } else {
            val link = "$base/#/setup/$code"
            Text("Scan this with your main phone's camera, or open the link on any computer with Tailscale, to create the owner account.", color = Tokens.text2)
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { QrCard(link, code) }
            Text(link, color = Tokens.text2, style = MaterialTheme.typography.bodyMedium)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = { ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, link), "Share link")) }) { Text("Share link") }
                OutlinedButton(onClick = {
                    (ctx.getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager).setPrimaryClip(android.content.ClipData.newPlainText("Rouse", link))
                }) { Text("Copy link") }
            }
            TextButton(onClick = done) { Text("Do this later", color = Tokens.text2) }
        }
    }
}

// ---------------- home ----------------

@Composable
private fun Home(prefs: Prefs, go: (Screen) -> Unit) {
    val ctx = LocalContext.current
    val link by RouseService.link.collectAsState()
    val sessions by RouseService.sessions.collectAsState()
    var st by remember { mutableStateOf(JSONObject()) }
    LaunchedEffect(Unit) { while (true) { st = withContext(Dispatchers.IO) { status() }; delay(2000) } }
    val isHub = prefs.mode == "hub"
    val isPeer = prefs.mode == "peer"
    val ts = tailscaleIP()
    Page {
        Card {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(12.dp).background(if (link == "online" || ((isHub || isPeer) && st.optBoolean("running"))) Tokens.gradient else androidx.compose.ui.graphics.Brush.linearGradient(listOf(Tokens.text3, Tokens.text3)), CircleShape))
                Spacer(Modifier.width(12.dp))
                Text(if (isPeer) (if (st.optBoolean("running")) "Rouse is running" else "Rouse is starting…") else if (isHub) "Rouse Hub is running" else when (link) { "online" -> "Connected to your Hub"; "blocked" -> "Disconnected by your Hub"; "stopped" -> "Rouse is stopped"; else -> "Connecting to your Hub…" },
                    style = MaterialTheme.typography.titleLarge, color = Tokens.text1)
            }
            Spacer(Modifier.height(8.dp))
            if (isHub || isPeer) Text((if (isPeer) "Devices found: " else "Connected devices: ") + st.optInt("devices"), color = Tokens.text2)
            Text(ts?.let { "Reachable at ${Build.MODEL} ($it)" } ?: "Tailscale is off, so other devices can't reach this phone.", color = if (ts == null) Tokens.waking else Tokens.text2)
            if (link.startsWith("error")) Text(link.removePrefix("error: "), color = Tokens.danger)
        }
        if (sessions.isNotEmpty()) Card {
            Text("Someone is connected", style = MaterialTheme.typography.titleMedium, color = Tokens.text1)
            sessions.forEach { Text("${it.optString("user")} · ${it.optString("kind")}", color = Tokens.text2) }
            Spacer(Modifier.height(8.dp))
            Button(onClick = { Mobile.endAllSessions() }, colors = ButtonDefaults.buttonColors(containerColor = Tokens.danger.copy(alpha = .14f), contentColor = Tokens.danger)) { Text("End all sessions now") }
        }
        Card {
            if (isHub && st.optString("setupCode").isNotEmpty()) HomeRow(Icons.Outlined.QrCode, "Create your account", "Scan to set up the owner account") { go(Screen.Pair) }
            if (isHub || isPeer) HomeRow(Icons.Outlined.Dashboard, "Open dashboard", "All your devices, right here") { go(Screen.Dashboard) }
            HomeRow(Icons.Outlined.Shield, "Privacy & control", "Allow control, ask first, pause") { go(Screen.Privacy) }
            HomeRow(Icons.Outlined.Checklist, "Checklist", "Battery, Wi-Fi, Tailscale and permissions") { go(Screen.Checklist) }
            HomeRow(Icons.Outlined.Info, "About", "Rouse ${st.optString("version")} · MIT licence") {
                ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("https://github.com/Yozway/Rouse")))
            }
        }
    }
}

@Composable
private fun HomeRow(icon: ImageVector, title: String, desc: String, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Icon(icon, null, tint = Tokens.brand)
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f)) { Text(title, color = Tokens.text1, fontWeight = FontWeight.Medium); Text(desc, color = Tokens.text2, style = MaterialTheme.typography.bodyMedium) }
        Icon(Icons.Outlined.ChevronRight, null, tint = Tokens.text3)
    }
}

// ---------------- privacy ----------------

@Composable
private fun Privacy(back: () -> Unit) {
    val ctx = LocalContext.current
    var allow by remember { mutableStateOf(true) }
    var ask by remember { mutableStateOf(true) }
    var paused by remember { mutableStateOf(false) }
    var err by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        val p = withContext(Dispatchers.IO) { status() }.optJSONObject("privacy")
        if (p != null) { allow = p.optBoolean("allowControl"); ask = p.optBoolean("askConsent"); paused = p.optBoolean("paused") }
    }
    fun save() { err = Mobile.setPrivacy(allow, ask, paused).ifEmpty { null } }
    Page("Privacy & control", onBack = back) {
        Text("These switches on the phone always win: if control is off here, nobody can turn it on from the dashboard.", color = Tokens.text2)
        Card {
            Toggle("Allow remote control", "Screen, files and power actions from your other devices.", allow) { allow = it; save() }
            HorizontalDivider(color = Tokens.border)
            Toggle("Ask me first", "Each session needs your OK on this phone.", ask) { ask = it; save() }
            HorizontalDivider(color = Tokens.border)
            Toggle("Pause Rouse", "Turns off everything except basic status.", paused) { paused = it; save() }
        }
        err?.let { Text(it, color = Tokens.danger) }
        Card {
            Text("Remote control setup", style = MaterialTheme.typography.titleMedium, color = Tokens.text1)
            Spacer(Modifier.height(8.dp))
            Text("To let you control this phone from another device, Android needs two permissions. You do this once.", color = Tokens.text2)
            Spacer(Modifier.height(8.dp))
            Text("1. Accessibility: open the settings below, find Rouse, and turn it on." +
                (if (Build.VERSION.SDK_INT >= 33) " If Android says the setting is restricted: open App info → ⋮ → Allow restricted settings, then try again." else ""), color = Tokens.text1)
            Text("2. Screen sharing is asked each session: tap \"Start now\" (or \"Entire screen\") when it appears.", color = Tokens.text1)
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = { ctx.startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)) }) { Text(if (accessibilityOn(ctx)) "Accessibility ✓" else "Open Accessibility") }
                OutlinedButton(onClick = { ctx.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + ctx.packageName))) }) { Text("App info") }
            }
        }
    }
}

@Composable
private fun Toggle(title: String, desc: String, value: Boolean, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) { Text(title, color = Tokens.text1, fontWeight = FontWeight.Medium); Text(desc, color = Tokens.text2, style = MaterialTheme.typography.bodyMedium) }
        Switch(value, onChange, colors = SwitchDefaults.colors(checkedTrackColor = Tokens.brand, checkedThumbColor = Tokens.text1))
    }
}

// ---------------- dashboard (WebView) ----------------

private class Bridge { @JavascriptInterface fun localToken(): String = Mobile.localToken() }

@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun Dashboard(back: () -> Unit) {
    var web by remember { mutableStateOf<WebView?>(null) }
    BackHandler { if (web?.canGoBack() == true) web?.goBack() else back() }
    val port = remember { status().optInt("port", 8765).takeIf { it > 0 } ?: 8765 }
    AndroidView(modifier = Modifier.fillMaxSize().systemBarsPadding(), factory = { c ->
        WebView(c).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            setBackgroundColor(0xFF0B0D12.toInt())
            addJavascriptInterface(Bridge(), "RouseAndroid")
            webViewClient = object : WebViewClient() {
                // Keep the dashboard inside; open guide links in the browser.
                override fun shouldOverrideUrlLoading(view: WebView, req: android.webkit.WebResourceRequest): Boolean {
                    val u = req.url
                    if (u.host == "127.0.0.1" || u.host == "localhost") return false
                    c.startActivity(Intent(Intent.ACTION_VIEW, u)); return true
                }
            }
            loadUrl("http://127.0.0.1:$port/")
            web = this
        }
    })
}
