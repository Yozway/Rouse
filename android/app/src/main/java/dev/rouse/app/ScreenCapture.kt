package dev.rouse.app

import android.content.Context
import android.content.Intent
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaFormat
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Bundle
import android.os.Handler
import android.os.HandlerThread

/**
 * MediaProjection → VirtualDisplay → MediaCodec (H.264, Annex B) → Go.
 * Output buffers already carry start codes; SPS/PPS (codec config) are
 * prepended to the next keyframe so every keyframe is self-contained.
 */
class ScreenCapture(
    private val ctx: Context,
    private val resultCode: Int,
    private val data: Intent,
    maxW: Int, kbps: Int, private val fps: Int,
    private val sink: (ByteArray, Boolean) -> Unit,
) {
    companion object {
        /** Scale to at most maxW wide, even dimensions (encoders need them). */
        fun scaled(w: Int, h: Int, maxW: Int): Pair<Int, Int> {
            val s = if (w > maxW) maxW.toFloat() / w else 1f
            return ((w * s).toInt() and 1.inv()) to ((h * s).toInt() and 1.inv())
        }
    }

    val width: Int
    val height: Int
    private val bitrate = (kbps.coerceIn(500, 8000)) * 1000
    private var projection: MediaProjection? = null
    private var display: VirtualDisplay? = null
    private var codec: MediaCodec? = null
    private val thread = HandlerThread("rouse-capture").apply { start() }
    private var config: ByteArray? = null

    init {
        val m = ctx.resources.displayMetrics
        val (w, h) = scaled(m.widthPixels, m.heightPixels, maxW.coerceIn(480, 1920))
        width = w; height = h
    }

    fun start() {
        val mpm = ctx.getSystemService(MediaProjectionManager::class.java)
        val p = mpm.getMediaProjection(resultCode, data) ?: error("screen sharing was not granted")
        projection = p
        p.registerCallback(object : MediaProjection.Callback() { override fun onStop() { stop() } }, Handler(thread.looper))
        val fmt = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, width, height).apply {
            setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface)
            setInteger(MediaFormat.KEY_BIT_RATE, bitrate)
            setInteger(MediaFormat.KEY_FRAME_RATE, fps.coerceIn(5, 30))
            setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 2)
            setLong(MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER, 1_000_000L / 5) // keep frames flowing on a static screen
            setInteger(MediaFormat.KEY_PROFILE, MediaCodecInfo.CodecProfileLevel.AVCProfileBaseline)
            setInteger(MediaFormat.KEY_LEVEL, MediaCodecInfo.CodecProfileLevel.AVCLevel31)
            setInteger(MediaFormat.KEY_LATENCY, 0)
        }
        val c = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
        c.setCallback(object : MediaCodec.Callback() {
            override fun onInputBufferAvailable(codec: MediaCodec, index: Int) {}
            override fun onOutputBufferAvailable(codec: MediaCodec, index: Int, info: MediaCodec.BufferInfo) {
                try {
                    val buf = codec.getOutputBuffer(index) ?: return
                    val bytes = ByteArray(info.size)
                    buf.position(info.offset); buf.get(bytes)
                    if (info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG != 0) {
                        config = bytes
                    } else if (info.size > 0) {
                        val key = info.flags and MediaCodec.BUFFER_FLAG_KEY_FRAME != 0
                        val cfg = config
                        sink(if (key && cfg != null) cfg + bytes else bytes, key)
                    }
                    codec.releaseOutputBuffer(index, false)
                } catch (_: IllegalStateException) { /* stopped */ }
            }
            override fun onError(codec: MediaCodec, e: MediaCodec.CodecException) { stop() }
            override fun onOutputFormatChanged(codec: MediaCodec, format: MediaFormat) {}
        }, Handler(thread.looper))
        c.configure(fmt, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
        val surface = c.createInputSurface()
        c.start()
        codec = c
        display = p.createVirtualDisplay("rouse", width, height, ctx.resources.displayMetrics.densityDpi,
            DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR, surface, null, null)
    }

    fun keyframe() {
        runCatching { codec?.setParameters(Bundle().apply { putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME, 0) }) }
    }

    @Synchronized
    fun stop() {
        runCatching { display?.release() }; display = null
        runCatching { codec?.stop(); codec?.release() }; codec = null
        runCatching { projection?.stop() }; projection = null
        thread.quitSafely()
    }
}
