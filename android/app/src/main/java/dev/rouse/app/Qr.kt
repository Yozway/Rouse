package dev.rouse.app

import android.graphics.Bitmap
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.unit.dp
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter

fun qrBitmap(text: String, size: Int = 512): Bitmap {
    val m = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, size, size, mapOf(EncodeHintType.MARGIN to 1))
    val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.RGB_565)
    for (x in 0 until size) for (y in 0 until size) bmp.setPixel(x, y, if (m[x, y]) 0xFF12151C.toInt() else 0xFFFFFFFF.toInt())
    return bmp
}

/** QR on an always-white card for scanner reliability (03 §5 QRCard). */
@Composable
fun QrCard(text: String, caption: String? = null) {
    val bmp = remember(text) { qrBitmap(text) }
    Column(
        Modifier.background(Color.White, RoundedCornerShape(16.dp)).padding(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Image(bmp.asImageBitmap(), contentDescription = "QR code", modifier = Modifier.size(240.dp), filterQuality = FilterQuality.None)
        if (caption != null) androidx.compose.material3.Text(caption, color = Color(0xFF12151C), modifier = Modifier.padding(top = 8.dp))
    }
}
