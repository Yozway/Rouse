package dev.rouse.app

import android.content.Context

class Prefs(ctx: Context) {
    private val p = ctx.getSharedPreferences("rouse", Context.MODE_PRIVATE)
    var mode: String
        get() = p.getString("mode", "") ?: ""
        set(v) = p.edit().putString("mode", v).apply()
    var configured: Boolean
        get() = p.getBoolean("configured", false)
        set(v) = p.edit().putBoolean("configured", v).apply()
}
