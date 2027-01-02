package app.syncsave.android

import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Rect
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.util.Log
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiDevice
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
val app: SyncSaveApp get() = instrumentation.targetContext.applicationContext as SyncSaveApp
val device: UiDevice get() = UiDevice.getInstance(instrumentation)

/** One line of the job summary. */
fun report(line: String) {
    Log.i("SyncSaveTrial", "API ${Build.VERSION.SDK_INT}: $line")
}

fun shell(command: String): String =
    ParcelFileDescriptor.AutoCloseInputStream(instrumentation.uiAutomation.executeShellCommand(command))
        .use { it.readBytes().decodeToString() }

fun <T> onMain(work: () -> T): T {
    var out: Result<T>? = null
    instrumentation.runOnMainSync { out = runCatching(work) }
    return out!!.getOrThrow()
}

/** Gives an order to the host side (internal/e2e/harness_test.go). */
fun host(path: String, vararg query: Pair<String, String>): String {
    val q = query.joinToString("&") { (k, v) -> "$k=${URLEncoder.encode(v, "UTF-8")}" }
    val c = URL("http://127.0.0.1:8090/$path?$q").openConnection() as HttpURLConnection
    c.readTimeout = 60_000
    assertEquals("order $path", 200, c.responseCode)
    return c.inputStream.reader().use { it.readText() }
}

fun <T : Any> eventually(what: String, seconds: Int = 15, read: () -> T?): T {
    val end = SystemClock.elapsedRealtime() + seconds * 1000
    while (true) {
        read()?.let { return it }
        if (SystemClock.elapsedRealtime() > end) throw AssertionError("not seen in $seconds s: $what; model ${safeModel()}")
        SystemClock.sleep(100)
    }
}

/** The model without what a log must not hold. */
private fun safeModel() = onMain { app.session.model }.copy(code = null, link = null)

fun await(what: String, seconds: Int = 15, condition: (Model) -> Boolean): Model =
    eventually(what, seconds) { onMain { app.session.model }.takeIf(condition) }

fun awaitScreen(screen: Screen, seconds: Int = 15) = await("$screen", seconds) { it.screen == screen && !it.busy }

fun open() {
    app.startActivity(
        app.packageManager.getLaunchIntentForPackage(app.packageName)!!.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
    )
    activity()
    // A test that stops the emulator at once uncovers SyncSave, which asks.
    onMain {
        val s = app.session
        if (s.model.screen == Screen.GATE && s.model.gate?.returned == true && s.model.gate?.doubt == false) {
            s.back()
            if (s.model.screen == Screen.GAME) s.back()
        }
    }
}

fun activity(): MainActivity = eventually("the activity") {
    onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).firstOrNull() as? MainActivity }
}

/** A console just installed, and an empty Service. */
fun fresh(language: String = "en") {
    host("reset")
    onMain {
        ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).forEach { it.finishAndRemoveTask() }
    }
    SystemClock.sleep(500)
    // The test before may have left a synchronisation that waits for a save to
    // stand still: it would write its state over the one of this test. An answer
    // may start another one.
    repeat(3) {
        app.session.awaitCore(60)
        SystemClock.sleep(200)
    }
    app.stateDir.deleteRecursively()
    onMain {
        // Folders another test linked would start a synchronisation.
        for (kept in listOf("folders", "background", "updates")) app.getSharedPreferences(kept, 0).edit().clear().commit()
        app.getSharedPreferences("settings", 0).edit().clear().putString("language", language).commit()
        app.startSession()
    }
    open()
    awaitScreen(Screen.WELCOME)
}

fun text(key: String, vararg args: Pair<String, Any>) = onMain { Texts(app).get(key, *args) }

/** What the player reads. */
fun awaitText(text: String, seconds: Int = 15) {
    eventually("the text \"$text\"", seconds) { device.findObject(By.textContains(text)) }
}

// The gamepad.

fun press(key: Int) {
    // On a slow runner, the window of a new activity takes the keys late: a
    // press before that goes nowhere.
    eventually("a window that takes the keys", 60) {
        // "Pixel Launcher isn't responding", from a slow start of the emulator.
        device.findObject(By.res("android", "aerr_wait"))?.let { box -> runCatching { box.click() } }
        onMain {
            ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).any { it.hasWindowFocus() }
        }.takeIf { it }
    }
    val now = SystemClock.uptimeMillis()
    for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
        val event = KeyEvent(
            now, SystemClock.uptimeMillis(), action, key, 0, 0, -1, 0, 0,
            android.view.InputDevice.SOURCE_GAMEPAD or android.view.InputDevice.SOURCE_DPAD,
        )
        assertTrue(instrumentation.uiAutomation.injectInputEvent(event, true))
    }
    instrumentation.waitForIdleSync()
}

/** The focus always shows (E10-REQ-17). */
fun focused(): Any = onMain {
    val view = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().currentFocus
    assertNotNull("no focus on ${app.session.model.screen}", view)
    assertTrue("the focus does not show", view!!.isFocused && view is Choice)
    view.tag
}

/** Goes to a button with the cross, never by a shortcut, then presses A. */
fun pad(button: String) {
    walk(button)
    press(KeyEvent.KEYCODE_BUTTON_A)
}

/** Presses the cross once; false when the focus did not move. */
private fun step(key: Int, seen: MutableList<Any>): Boolean {
    val before = focused()
    press(key)
    seen += focused()
    return seen.last() != before
}

fun walk(button: String) {
    if (focused() == button) return
    if (button.startsWith(GAME)) return walkGames(button)
    if (onMain { app.session.model.screen } == Screen.HOME && shows("missing")) return walkShelf(button)
    val seen = mutableListOf(focused())
    repeat(2) {
        for (vertical in listOf(KeyEvent.KEYCODE_DPAD_DOWN, KeyEvent.KEYCODE_DPAD_UP)) {
            for (row in 0 until 12) {
                for (side in listOf(KeyEvent.KEYCODE_DPAD_RIGHT, KeyEvent.KEYCODE_DPAD_LEFT)) {
                    while (step(side, seen)) if (seen.last() == button) return
                }
                if (!step(vertical, seen)) break
                if (seen.last() == button) return
            }
        }
    }
    throw AssertionError("the cross never reaches $button: $seen")
}

private const val GAME = "game-"

/** The games are a column of their own: to the right of the buttons, or under
 *  them on a screen held upright; then along it. */
private fun walkGames(button: String) {
    val index = { tag: Any -> "$tag".removePrefix(GAME).toInt() }
    if (!"${focused()}".startsWith(GAME)) press(KeyEvent.KEYCODE_DPAD_RIGHT)
    for (i in 1..6) if (!"${focused()}".startsWith(GAME)) press(KeyEvent.KEYCODE_DPAD_DOWN)
    val seen = mutableListOf(focused())
    while (seen.last() != button) {
        assertTrue("the cross leaves the games, or stays: $seen", "${seen.last()}".startsWith(GAME) && seen.size < 40)
        press(if (index(seen.last()) < index(button)) KeyEvent.KEYCODE_DPAD_DOWN else KeyEvent.KEYCODE_DPAD_UP)
        seen += focused()
    }
}

/** On the shelf, each press goes towards the button: along the games, which the
 *  ring enters on the one chosen only, or by where things are above and below. */
private fun walkShelf(button: String) {
    val cart = { tag: Any -> "$tag".startsWith("title-") || tag == "missing" }
    for (i in 1..3) if (cart(button) && !cart(focused())) press(KeyEvent.KEYCODE_BUTTON_B)
    val seen = mutableListOf(focused())
    while (seen.last() != button) {
        val way = onMain {
            val root = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window.decorView
            val to = root.findViewWithTag<View>(button) ?: return@onMain null
            val from = root.findFocus()
            val (a, b) = listOf(from, to).map { v -> IntArray(2).also(v::getLocationOnScreen) }
            when {
                !(cart(button) && cart(from.tag)) && b[1] >= a[1] + from.height * 3 / 4 -> KeyEvent.KEYCODE_DPAD_DOWN
                !(cart(button) && cart(from.tag)) && b[1] + to.height * 3 / 4 <= a[1] -> KeyEvent.KEYCODE_DPAD_UP
                b[0] + to.width / 2 > a[0] + from.width / 2 -> KeyEvent.KEYCODE_DPAD_RIGHT
                else -> KeyEvent.KEYCODE_DPAD_LEFT
            }
        }
        assertTrue("the cross does not reach $button: $seen", way != null && seen.size < 60 && (seen.size < 4 || seen.takeLast(4).toSet().size > 1))
        press(way!!)
        seen += focused()
    }
}

/** Whether the screen has this button. */
fun shows(button: String) = onMain {
    ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).firstOrNull()?.window?.decorView?.findViewWithTag<View>(button) != null
}

/** "Who plays?" comes first when SyncSave opens: the same player goes on. */
fun samePlayer() {
    if (await("who plays, or the games") { (it.screen == Screen.PLAYERS || it.screen == Screen.HOME) && !it.busy }.screen == Screen.PLAYERS) {
        press(KeyEvent.KEYCODE_BUTTON_A)
        awaitScreen(Screen.HOME)
    }
}

/** From the home screen to the page of an emulator. */
fun emulatorPage(id: String) {
    if (!shows("app-$id")) pad("missing")
    pad("app-$id")
    awaitScreen(Screen.GAMES)
}

/** Touches a button with the finger. */
fun touch(button: String) {
    val spot = eventually("the button $button") {
        onMain {
            val root = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).firstOrNull()?.window?.decorView
            val view = root?.findViewWithTag<View>(button) ?: return@onMain null
            view.requestRectangleOnScreen(Rect(0, 0, view.width, view.height), true)
            if (view.width == 0) return@onMain null
            val at = IntArray(2).also(view::getLocationOnScreen)
            Pair(at[0] + view.width / 2, at[1] + view.height / 2)
        }
    }
    SystemClock.sleep(150)
    device.click(spot.first, spot.second)
    instrumentation.waitForIdleSync()
}

// The screens.

/** Keeps a picture of the screen for the artifact of the job, and checks
 *  that no text is cut. */
fun picture(name: String) {
    instrumentation.waitForIdleSync()
    checkTexts(name)
    SystemClock.sleep(300)
    shell("screencap -p /sdcard/SyncSaveScreens/$name.png")
}

fun checkTexts(where: String) = onMain {
    val root = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window.decorView
    val bad = mutableListOf<String>()
    fun visit(v: View) {
        if (v is TextView && v.isShown && v.text.isNotEmpty()) {
            val layout = v.layout
            if (layout == null) return
            val room = v.height - v.paddingTop - v.paddingBottom
            val parent = v.parent as? ViewGroup
            if (parent != null && v.bottom > parent.height - parent.paddingBottom) bad += "\"${v.text}\" leaves its frame"
            if (layout.height > room && v.contentDescription == null) bad += "\"${v.text}\" needs ${layout.height} px of height, has $room"
            for (line in 0 until layout.lineCount) {
                if (layout.getEllipsisCount(line) > 0 && v.contentDescription == null) bad += "\"${v.text}\" is shortened"
                val end = layout.getLineEnd(line)
                val cut = end in 1 until v.text.length && v.text[end - 1].isLetterOrDigit() && v.text[end].isLetterOrDigit()
                // A name cut on purpose is whole in its description. An address or a name of 64 signs has no other place to break.
                if (cut && v.contentDescription == null && !v.text.contains("/") && !v.text.contains("_")) bad += "\"${v.text}\" breaks inside a word"
            }
            if (v.text.startsWith("android.") || v.text.startsWith("console.") || v.text.contains("{")) bad += "raw message ${v.text}"
        }
        if (v is ViewGroup) for (i in 0 until v.childCount) visit(v.getChildAt(i))
    }
    visit(root)
    assertTrue("$where: $bad", bad.isEmpty())
}

/** Reads the QR code on the screen, which must show whole, its quiet zone
 *  included. It is given alone to the reader, as pure as it is drawn. */
fun readQr(): String {
    SystemClock.sleep(500)
    val box = onMain {
        fun find(v: View): QrView? =
            v as? QrView ?: (v as? ViewGroup)?.let { g -> (0 until g.childCount).firstNotNullOfOrNull { find(g.getChildAt(it)) } }
        val view = find(ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window.decorView)!!
        val visible = Rect()
        assertTrue(view.getGlobalVisibleRect(visible))
        assertEquals("the QR code is cut", view.width to view.height, visible.width() to visible.height())
        val at = IntArray(2).also(view::getLocationOnScreen)
        Rect(at[0], at[1], at[0] + view.width, at[1] + view.height)
    }
    val shot = instrumentation.uiAutomation.takeScreenshot().copy(Bitmap.Config.ARGB_8888, false)
    val pixels = IntArray(box.width() * box.height())
    shot.getPixels(pixels, 0, box.width(), box.left, box.top, box.width(), box.height())
    val source = BinaryBitmap(HybridBinarizer(RGBLuminanceSource(box.width(), box.height(), pixels)))
    return QRCodeReader().decode(source, mapOf(DecodeHintType.PURE_BARCODE to true)).text
}
