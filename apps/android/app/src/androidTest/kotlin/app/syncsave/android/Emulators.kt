package app.syncsave.android

import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.provider.Settings
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiScrollable
import androidx.test.uiautomator.UiSelector
import androidx.test.uiautomator.Until
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Save
import app.syncsave.saf.SafDocuments
import org.junit.Assert.assertEquals
import java.io.ByteArrayInputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.regex.Pattern
import java.util.zip.ZipInputStream

// The emulators of the player, and the folders of the cases of
// internal/androidpc, the same ones a Linux PC reads on the host.

private const val STORAGE = "/sdcard"

/** The fake emulators, by the name of their APK in /data/local/tmp. */
val PACKAGES = mapOf(
    "melonds" to "me.magnum.melonds", "retroplay" to "com.retroarch",
    "retrosite" to "com.retroarch.aarch64", "eden" to "dev.eden.eden_emulator",
)

fun install(vararg emulators: String) = emulators.forEach {
    val out = shell("pm install -t /data/local/tmp/emulators-$it-debug.apk")
    check("Success" in out) { "$it: $out" }
}

fun uninstall(vararg emulators: String) = emulators.forEach { shell("pm uninstall ${PACKAGES[it]}") }

/** A console without any emulator nor folder. */
fun freshFolders(language: String = "en") {
    uninstall(*PACKAGES.keys.toTypedArray())
    for (folder in listOf("Roms", "Saves", "RetroArch")) shell("rm -rf $STORAGE/$folder")
    fresh(language)
}

private fun tree(case: String, role: String): Map<String, ByteArray> {
    val c = URL("http://127.0.0.1:8090/tree?case=$case&role=$role").openConnection() as HttpURLConnection
    check(c.responseCode == 200) { "tree $case" }
    val out = LinkedHashMap<String, ByteArray>()
    ZipInputStream(ByteArrayInputStream(c.inputStream.readBytes())).use { zip ->
        while (true) {
            val entry = zip.nextEntry ?: break
            out[entry.name] = zip.readBytes()
        }
    }
    return out
}

/** Puts a folder of a case in the shared storage, as the player did: app.sh
 *  left them all in /data/local/tmp/trees. */
fun store(case: String, role: String, folder: String) {
    shell("rm -rf $STORAGE/$folder")
    shell("cp -r /data/local/tmp/trees/$case-$role $STORAGE/$folder")
    check(shell("ls $STORAGE/$folder").isNotBlank()) { "$folder is not in the shared storage" }
}

/** Puts it in the private folder of an emulator. */
fun fill(emulator: String, case: String) {
    control(emulator, "reset")
    for ((name, data) in tree(case, "saves")) control(emulator, "write", Bundle().apply {
        putString("path", name)
        putByteArray("data", data)
    })
}

fun control(emulator: String, method: String, extras: Bundle? = null): Bundle =
    app.contentResolver.acquireUnstableContentProviderClient("${PACKAGES[emulator]}.control")!!.use {
        it.call(method, if (emulator == "eden") "folders" else "files", extras)!!
    }

fun journal(emulator: String, what: String): List<String> = control(emulator, what).getStringArrayList("names")!!

/** Every file of a folder of the shared storage, its content and its date. */
fun state(folder: String) = shell("find $STORAGE/$folder -type f -exec md5sum {} +") + shell("ls -lR $STORAGE/$folder")

/** Chooses a folder in the picker of Android, as the player does: path is
 *  what to open from where the picker opens. */
fun pickFolder(vararg path: String) {
    val picker = eventually("the picker", 30) {
        device.currentPackageName?.takeIf { it.contains("documentsui") }
    }
    for (name in path) {
        val label = By.pkg(picker).text(name)
        if (device.wait(Until.hasObject(label), 4_000) != true) {
            runCatching { UiScrollable(UiSelector().scrollable(true)).scrollTextIntoView(name) }
        }
        eventually("the folder $name", 20) { device.findObject(label) }.click()
        SystemClock.sleep(1_000)
    }
    val use = By.text(Pattern.compile("use this folder", Pattern.CASE_INSENSITIVE)).enabled(true)
    val allow = By.text(Pattern.compile("allow", Pattern.CASE_INSENSITIVE)).enabled(true)
    eventually("the end of the picker", 60) {
        val button = device.findObject(allow) ?: device.findObject(use)
        runCatching { button?.click() } // the screen may change under it
        SystemClock.sleep(700)
        true.takeIf { device.currentPackageName == app.packageName }
    }
    await("the answer", 30) { !it.busy }
}

/** Goes back to the top of the storage, for a folder away from the DS games
 *  the picker opened on. */
fun openStorage() {
    val picker = eventually("the picker", 30) { device.currentPackageName?.takeIf { it.contains("documentsui") } }
    for (folder in listOf("more", "nds")) {
        eventually("the folder $folder", 20) { device.findObject(By.pkg(picker).text(folder)) }
        device.pressBack()
        SystemClock.sleep(1_000)
    }
}

/** Goes to another place in the menu of the picker, as the player does for an
 *  SD card or an emulator. */
fun openRoot(title: String) {
    val picker = eventually("the picker", 30) { device.currentPackageName?.takeIf { it.contains("documentsui") } }
    eventually("the menu of the picker", 20) { device.findObject(By.pkg(picker).desc("Show roots")) }.click()
    SystemClock.sleep(1_000)
    // The folder of the same name shows behind the menu.
    eventually("$title in the menu", 20) {
        device.findObject(By.res(Pattern.compile(".*:id/roots_list")))?.findObject(By.text(title))
    }.click()
    SystemClock.sleep(1_000)
}

/** Goes to the storage of the console in the menu of the picker. */
fun openDevice() {
    val picker = eventually("the picker", 30) { device.currentPackageName?.takeIf { it.contains("documentsui") } }
    eventually("the menu of the picker", 20) { device.findObject(By.pkg(picker).desc("Show roots")) }.click()
    SystemClock.sleep(1_000)
    val names = listOfNotNull(Settings.Global.getString(app.contentResolver, Settings.Global.DEVICE_NAME), Build.MODEL, "Internal storage")
    val menu = By.res(Pattern.compile(".*:id/roots_list"))
    eventually("the storage in the menu: $names", 20) {
        device.findObject(menu)?.let { list -> names.firstNotNullOfOrNull { list.findObject(By.text(it)) } }
    }.click()
    SystemClock.sleep(1_000)
}

/** From the home screen to the folder of an emulator: the only one there is
 *  to link comes without a question. */
fun openFolder(emulator: String) {
    if (!shows("find")) pad("missing")
    pad("find")
    val m = await("the emulators") { (it.screen == Screen.EMULATORS || it.screen == Screen.FOLDER) && !it.busy }
    if (m.screen == Screen.EMULATORS) pad("emulator-$emulator")
    assertEquals(emulator, onMain { app.session.model.app })
    assertEquals("pick", focused())
}

fun awaitGames(id: String): Linked {
    val m = await("the games of $id", 60) { m -> !m.busy && !m.scanning && m.folders.any { it.id == id && it.read } }
    return m.folders.first { it.id == id }
}

fun treeUri(id: String, role: String): Uri =
    Uri.parse(app.getSharedPreferences("folders", 0).getString("$id.$role", null)!!)

/** The saves recognised, written as the Daemon of the PC does on the host. */
fun lines(l: Linked): List<String> = SafDocuments(app, treeUri(l.id, "saves")).use { documents ->
    val saves = Mobile.newSaves(documents)
    l.games.filter { it.status == "known" }.map { g ->
        val at = g.paths.single().removePrefix("/${l.id}/saves/")
        val save = Save()
        if (l.id == "eden") {
            save.dir = "/$at"
            save.patterns = "**"
        } else {
            save.dir = "/" + at.substringBeforeLast('/', "")
            save.file = at.substringAfterLast('/')
        }
        "$at|${g.key}|${saves.versionID(save)}"
    }.sorted()
}

fun pcSaves(case: String, profile: String = "") = host("pcsaves", "case" to case, "profile" to profile).lines().sorted()

/** The access of the folder is taken back, as from the settings of Android. */
fun withdraw(id: String, role: String) = app.contentResolver.releasePersistableUriPermission(
    treeUri(id, role), Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
)
