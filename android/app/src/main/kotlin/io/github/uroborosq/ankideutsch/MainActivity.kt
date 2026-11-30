package io.github.uroborosq.ankideutsch

import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import io.github.uroborosq.ankideutsch.anki.AnkiDroidBridge
import io.github.uroborosq.ankideutsch.anki.ContentProviderStore
import io.github.uroborosq.ankideutsch.core.GoCore
import io.github.uroborosq.ankideutsch.dict.DictionaryDownloader
import io.github.uroborosq.ankideutsch.ui.AppScreen
import io.github.uroborosq.ankideutsch.ui.AppSurface
import io.github.uroborosq.ankideutsch.ui.MainViewModel
import io.github.uroborosq.ankideutsch.ui.Message
import java.io.File

/**
 * The Android composition root (the counterpart of cmd/anki): it checks that
 * AnkiDroid is reachable, wires the Go core to it, and hands the UI to
 * [MainViewModel].
 */
class MainActivity : ComponentActivity() {
    private enum class Access { NOT_INSTALLED, NEEDS_PERMISSION, GRANTED }

    private val viewModel: MainViewModel by viewModels()

    private var access by mutableStateOf(Access.NEEDS_PERMISSION)
    private var denied by mutableStateOf(false)

    private val requestPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
            denied = !granted
            refreshAccess()
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        setContent {
            AppTheme {
                AppSurface {
                    when (access) {
                        Access.NOT_INSTALLED -> NotInstalled()
                        Access.NEEDS_PERMISSION -> NeedsPermission()
                        Access.GRANTED -> App()
                    }
                }
            }
        }
    }

    /** The user may come back from the store, AnkiDroid or system settings. */
    override fun onResume() {
        super.onResume()
        refreshAccess()
    }

    private fun refreshAccess() {
        access = when {
            !ContentProviderStore.isInstalled(this) -> Access.NOT_INSTALLED
            checkSelfPermission(ContentProviderStore.PERMISSION) != PackageManager.PERMISSION_GRANTED ->
                Access.NEEDS_PERMISSION
            else -> Access.GRANTED
        }

        if (access == Access.GRANTED) startCore()
    }

    private fun startCore() {
        val dictionary = File(filesDir, DictionaryDownloader.FILE_NAME)
        // The view model outlives this Activity (rotation) and keeps these
        // lambdas: they must capture the application context, never `this`.
        val appContext = applicationContext

        viewModel.start(
            coreFactory = {
                GoCore(AnkiDroidBridge(ContentProviderStore(appContext)), dictionary.path)
            },
            installDictionary = { onProgress ->
                DictionaryDownloader.open().use { DictionaryDownloader.install(it, dictionary, onProgress) }
            },
        )
    }

    @Composable
    private fun App() {
        val screen by viewModel.screen.collectAsState()
        val dict by viewModel.dict.collectAsState()

        BackHandler { if (!viewModel.back()) finish() }
        AppScreen(screen, dict, viewModel)
    }

    @Composable
    private fun NotInstalled() {
        Message("AnkiDroid is not installed. Anki Deutsch stores its cards in AnkiDroid.") {
            Button(onClick = ::openStore) { Text("Install AnkiDroid") }
            OutlinedButton(onClick = ::refreshAccess) { Text("Retry") }
        }
    }

    @Composable
    private fun NeedsPermission() {
        val text = buildString {
            append("Anki Deutsch needs access to your AnkiDroid collection.")
            if (denied) {
                append(
                    "\n\nIf no dialog appears, open AnkiDroid once and try again, " +
                        "or grant the permission in system settings.",
                )
            }
        }

        Message(text) {
            Button(onClick = { requestPermission.launch(ContentProviderStore.PERMISSION) }) { Text("Grant access") }
            if (denied) {
                OutlinedButton(onClick = ::openAppSettings) { Text("Open settings") }
            }
        }
    }

    private fun openStore() {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("market://details?id=$ANKIDROID")))
        } catch (_: ActivityNotFoundException) {
            // No app store on this device: fall back to F-Droid's web page.
            open(Intent(Intent.ACTION_VIEW, Uri.parse("https://f-droid.org/packages/$ANKIDROID/")))
        }
    }

    private fun openAppSettings() =
        open(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))

    private fun open(intent: Intent) {
        try {
            startActivity(intent)
        } catch (_: ActivityNotFoundException) {
            // Nothing can handle it; the on-screen text already says what to do.
        }
    }

    private companion object {
        const val ANKIDROID = "com.ichi2.anki"
    }
}

@Composable
private fun AppTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val context = LocalContext.current
    val colors = when {
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S ->
            if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        dark -> darkColorScheme()
        else -> lightColorScheme()
    }

    MaterialTheme(colorScheme = colors, content = content)
}
