package app.syncsave.trial

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.provider.DocumentsContract
import android.util.Log
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiDevice
import androidx.test.uiautomator.Until
import app.syncsave.core.mobiletest.Outside
import java.util.regex.Pattern

const val FAKES = "app.syncsave.fakes"

val context: Context get() = InstrumentationRegistry.getInstrumentation().targetContext

/** One line of the job summary. */
fun report(line: String) {
    Log.i("SyncSaveTrial", "API ${Build.VERSION.SDK_INT}: $line")
}

fun shell(command: String): String =
    ParcelFileDescriptor.AutoCloseInputStream(
        InstrumentationRegistry.getInstrumentation().uiAutomation.executeShellCommand(command),
    ).use { it.readBytes().decodeToString() }

fun control(place: Place, method: String, extras: Bundle? = null): Bundle =
    requireNotNull(context.contentResolver.acquireUnstableContentProviderClient("$FAKES.control")).use {
        requireNotNull(it.call(method, place.fake, extras))
    }

fun reset(place: Place) {
    if (place != Place.SHARED) control(place, "reset")
}

fun names(place: Place, method: String): List<String> = control(place, method).getStringArrayList("names")!!

/** Writes as the emulator would: through its own process for a fake, and
 *  over the document itself for the shared storage. */
fun outside(place: Place) = Outside { path, data ->
    if (place != Place.SHARED) {
        control(place, "write", Bundle().apply {
            putString("path", path.removePrefix("/"))
            putByteArray("data", data)
        })
    } else {
        val tree = requireNotNull(place.tree(context))
        val uri = DocumentsContract.buildDocumentUriUsingTree(tree, DocumentsContract.getTreeDocumentId(tree) + path)
        requireNotNull(context.contentResolver.openOutputStream(uri, "wt")).use { it.write(data) }
    }
}

fun suiteOf(place: Place) = suite(context, place, outside(place))

fun stopped(): Boolean =
    context.packageManager.getApplicationInfo(FAKES, 0).flags and ApplicationInfo.FLAG_STOPPED != 0

/** Waits for a condition, on the monotonic clock. */
fun eventually(seconds: Int = 10, condition: () -> Boolean): Boolean {
    val end = SystemClock.elapsedRealtime() + seconds * 1000
    while (SystemClock.elapsedRealtime() < end) {
        if (condition()) return true
        SystemClock.sleep(200)
    }
    return condition()
}

/** Authorises a folder in the picker of Android, as the player does. */
fun pick(place: Place): Uri {
    val device = UiDevice.getInstance(InstrumentationRegistry.getInstrumentation())
    context.startActivity(
        Intent(context, PickActivity::class.java).putExtra("place", place.name)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK),
    )
    val use = By.text(Pattern.compile("use this folder", Pattern.CASE_INSENSITIVE)).enabled(true)
    val allow = By.text(Pattern.compile("allow", Pattern.CASE_INSENSITIVE)).enabled(true)
    val end = SystemClock.elapsedRealtime() + 90_000
    while (place.tree(context) == null && SystemClock.elapsedRealtime() < end) {
        device.findObject(By.res("android", "aerr_wait"))?.click() // "... isn't responding"
        val button = device.wait(Until.findObject(allow), 1_500) ?: device.wait(Until.findObject(use), 1_500)
        runCatching { button?.click() } // the screen may change under it
        eventually(3) { place.tree(context) != null }
    }
    return requireNotNull(place.tree(context)) {
        "no access to $place; on screen: " + device.findObjects(By.textContains("")).mapNotNull { it.text }
    }
}
