package dev.rouse.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean

/** "Allow Minh to control this phone?" over the lock screen, with a 30 s countdown. */
class ConsentActivity : ComponentActivity() {
    data class Request(val user: String, val kind: String, val latch: CountDownLatch, val answer: AtomicBoolean)
    companion object { @Volatile var pending: Request? = null }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val req = pending ?: run { finish(); return }
        setContent {
            RouseTheme {
                var left by remember { mutableIntStateOf(30) }
                LaunchedEffect(Unit) { while (left > 0) { delay(1000); left-- }; answer(req, false) }
                AlertDialog(
                    onDismissRequest = { answer(req, false) },
                    title = { Text("${req.user} wants to use this phone") },
                    text = { Column { Text("Allow ${req.kind} access through Rouse?"); Spacer(Modifier.height(8.dp)); Text("Refused automatically in $left s.", color = Tokens.text2) } },
                    confirmButton = { GradientButton("Allow", onClick = { answer(req, true) }) },
                    dismissButton = { TextButton(onClick = { answer(req, false) }) { Text("Deny", color = Tokens.text1) } },
                    containerColor = Tokens.surface1,
                )
            }
        }
    }

    private fun answer(r: Request, ok: Boolean) {
        r.answer.set(ok); r.latch.countDown(); finish()
    }
}
