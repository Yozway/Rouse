package dev.rouse.app

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.RemoteInput
import dev.rouse.core.mobile.Mobile

/** Starts Rouse after a reboot or app update, if it was set up. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        if (Prefs(ctx).configured) RouseService.start(ctx)
    }
}

/** Notification buttons: Allow/Deny consent, Stop sessions, Reply to a message. */
class ActionReceiver : BroadcastReceiver() {
    companion object {
        const val ALLOW = "allow"; const val DENY = "deny"; const val END_ALL = "end_all"; const val REPLY = "reply"
        const val KEY_REPLY = "reply_text"
        fun intent(ctx: Context, action: String, mutable: Boolean = false): PendingIntent =
            PendingIntent.getBroadcast(ctx, action.hashCode(), Intent(ctx, ActionReceiver::class.java).setAction(action),
                PendingIntent.FLAG_UPDATE_CURRENT or (if (mutable) PendingIntent.FLAG_MUTABLE else PendingIntent.FLAG_IMMUTABLE))
    }
    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.action) {
            ALLOW, DENY -> ConsentActivity.pending?.let { it.answer.set(intent.action == ALLOW); it.latch.countDown() }
            END_ALL -> Mobile.endAllSessions()
            REPLY -> RemoteInput.getResultsFromIntent(intent)?.getCharSequence(KEY_REPLY)?.let {
                Mobile.sendChat(it.toString())
                ctx.getSystemService(android.app.NotificationManager::class.java).cancel(4)
            }
        }
    }
}
