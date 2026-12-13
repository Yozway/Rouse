package dev.rouse.app

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.graphics.Path
import android.os.Build
import android.os.Bundle
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo

/** Performs taps, swipes, typing and system buttons during a remote session. */
class RouseAccessibility : AccessibilityService() {
    companion object { @Volatile var instance: RouseAccessibility? = null }

    override fun onServiceConnected() { instance = this }
    override fun onDestroy() { instance = null; super.onDestroy() }
    override fun onAccessibilityEvent(event: AccessibilityEvent?) {}
    override fun onInterrupt() {}

    private fun gesture(path: Path, ms: Long) {
        val g = GestureDescription.Builder().addStroke(GestureDescription.StrokeDescription(path, 0, ms.coerceIn(1, 5000))).build()
        dispatchGesture(g, null, null)
    }
    fun tap(x: Float, y: Float) = gesture(Path().apply { moveTo(x, y) }, 50)
    fun longPress(x: Float, y: Float) = gesture(Path().apply { moveTo(x, y) }, 700)
    fun swipe(x1: Float, y1: Float, x2: Float, y2: Float, ms: Long) = gesture(Path().apply { moveTo(x1, y1); lineTo(x2, y2) }, ms)

    fun global(a: String) {
        performGlobalAction(when (a) {
            "back" -> GLOBAL_ACTION_BACK
            "home" -> GLOBAL_ACTION_HOME
            "recents" -> GLOBAL_ACTION_RECENTS
            "notifications" -> GLOBAL_ACTION_NOTIFICATIONS
            "lock" -> if (Build.VERSION.SDK_INT >= 28) GLOBAL_ACTION_LOCK_SCREEN else return
            else -> return
        })
    }

    fun lockScreen(): Boolean = Build.VERSION.SDK_INT >= 28 && performGlobalAction(GLOBAL_ACTION_LOCK_SCREEN)

    private fun focused(): AccessibilityNodeInfo? = rootInActiveWindow?.findFocus(AccessibilityNodeInfo.FOCUS_INPUT)

    /** Appends text to the focused field (there is no key injection without root). */
    fun typeText(s: String) {
        val n = focused() ?: return
        val cur = if (n.isShowingHintText) "" else (n.text?.toString() ?: "")
        val start = n.textSelectionStart.takeIf { it >= 0 } ?: cur.length
        val end = n.textSelectionEnd.takeIf { it >= 0 } ?: cur.length
        val next = cur.substring(0, start) + s + cur.substring(end)
        setText(n, next, start + s.length)
    }

    fun key(code: String) {
        when (code) {
            "Backspace" -> {
                val n = focused() ?: return
                val cur = if (n.isShowingHintText) "" else (n.text?.toString() ?: "")
                val end = n.textSelectionEnd.takeIf { it >= 0 } ?: cur.length
                val start = n.textSelectionStart.takeIf { it >= 0 } ?: end
                if (start != end) setText(n, cur.removeRange(start, end), start)
                else if (end > 0) setText(n, cur.removeRange(end - 1, end), end - 1)
            }
            "Enter", "NumpadEnter" -> {
                val n = focused() ?: return
                if (Build.VERSION.SDK_INT >= 30) n.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER.id) else typeText("\n")
            }
            "Escape", "BrowserBack" -> global("back")
            "Home" -> global("home")
        }
    }

    private fun setText(n: AccessibilityNodeInfo, text: String, cursor: Int) {
        n.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply { putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, text) })
        n.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, Bundle().apply {
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, cursor); putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, cursor)
        })
    }
}
