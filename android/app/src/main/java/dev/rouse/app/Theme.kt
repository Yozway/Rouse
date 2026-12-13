package dev.rouse.app

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** Mirrors web/src/styles/tokens.css (dark theme, the default). */
object Tokens {
    val bg = Color(0xFF0B0D12)
    val surface1 = Color(0xFF12151C)
    val surface2 = Color(0xFF1A1E27)
    val surface3 = Color(0xFF232834)
    val border = Color(0xFF262B36)
    val text1 = Color(0xFFEEF0F4)
    val text2 = Color(0xFFA3AAB8)
    val text3 = Color(0xFF6B7385)
    val brandA = Color(0xFFFFB547)
    val brandB = Color(0xFFFF5E7E)
    val brand = Color(0xFFFF8A4C)
    val onBrand = Color(0xFF1A1208)
    val online = Color(0xFF34D399)
    val waking = Color(0xFFFBBF24)
    val danger = Color(0xFFF87171)
    val gradient = Brush.linearGradient(listOf(brandA, brandB))
    val rMd = RoundedCornerShape(12.dp)
    val rLg = RoundedCornerShape(16.dp)
}

@Composable
fun RouseTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = darkColorScheme(
            primary = Tokens.brand, onPrimary = Tokens.onBrand, background = Tokens.bg, onBackground = Tokens.text1,
            surface = Tokens.surface1, onSurface = Tokens.text1, surfaceVariant = Tokens.surface2, onSurfaceVariant = Tokens.text2,
            outline = Tokens.border, error = Tokens.danger,
        ),
        typography = Typography(
            headlineMedium = MaterialTheme.typography.headlineMedium.copy(fontSize = 24.sp, lineHeight = 32.sp, fontWeight = FontWeight.SemiBold),
            titleLarge = MaterialTheme.typography.titleLarge.copy(fontSize = 20.sp, lineHeight = 28.sp, fontWeight = FontWeight.SemiBold),
            titleMedium = MaterialTheme.typography.titleMedium.copy(fontSize = 17.sp, lineHeight = 24.sp, fontWeight = FontWeight.SemiBold),
            bodyLarge = MaterialTheme.typography.bodyLarge.copy(fontSize = 15.sp, lineHeight = 22.sp),
            bodyMedium = MaterialTheme.typography.bodyMedium.copy(fontSize = 13.sp, lineHeight = 18.sp),
        ),
        content = content,
    )
}

/** Primary button: gradient, dark text, 52 dp tall (03 §5). */
@Composable
fun GradientButton(label: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    Button(
        onClick = onClick, enabled = enabled, contentPadding = PaddingValues(),
        colors = ButtonDefaults.buttonColors(containerColor = Color.Transparent, disabledContainerColor = Color.Transparent),
        shape = Tokens.rMd, modifier = modifier.heightIn(min = 52.dp),
    ) {
        Box(
            Modifier.fillMaxWidth().heightIn(min = 52.dp).clip(Tokens.rMd)
                .background(if (enabled) Tokens.gradient else Brush.linearGradient(listOf(Tokens.surface3, Tokens.surface3)))
                .padding(horizontal = 24.dp),
            contentAlignment = Alignment.Center,
        ) { Text(label, color = if (enabled) Tokens.onBrand else Tokens.text3, fontWeight = FontWeight.SemiBold, fontSize = 16.sp) }
    }
}

@Composable
fun Card(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Surface(color = Tokens.surface1, shape = Tokens.rLg, border = androidx.compose.foundation.BorderStroke(1.dp, Tokens.border), modifier = modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), content = content)
    }
}
