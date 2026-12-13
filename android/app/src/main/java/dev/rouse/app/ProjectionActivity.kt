package dev.rouse.app

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.media.projection.MediaProjectionManager
import android.os.Bundle
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/** Shows Android's "Start recording or casting?" prompt and hands the grant back to the service. */
class ProjectionActivity : Activity() {
    companion object {
        @Volatile private var latch: CountDownLatch? = null
        @Volatile private var result: Pair<Int, Intent>? = null

        /** Blocks (up to 30 s) until the person answers. Null if refused or no answer. */
        fun request(ctx: Context): Pair<Int, Intent>? {
            val l = CountDownLatch(1)
            latch = l; result = null
            ctx.startActivity(Intent(ctx, ProjectionActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            l.await(30, TimeUnit.SECONDS)
            latch = null
            return result
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val mpm = getSystemService(MediaProjectionManager::class.java)
        @Suppress("DEPRECATION")
        startActivityForResult(mpm.createScreenCaptureIntent(), 1)
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (resultCode == RESULT_OK && data != null) result = resultCode to data
        latch?.countDown()
        finish()
    }
}
