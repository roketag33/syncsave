package app.syncsave.android

import android.content.pm.PackageManager
import android.os.SystemClock
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters

private const val RETRO = "com.retroarch.aarch64"

/** "Play" with the RetroArch that players have: version 1.22.2 of its site
 *  (apps/android/ci/real-emulators.sh), a core that tells what it is given
 *  (apps/android/emulators/core), and invented games. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class RetroArchTest : WithThePc() {
    private fun told(what: String) = shell("logcat -d -v raw -s TrialCore:I").lines().filter { it.startsWith("$what=") }.map { it.substringAfter('=') }

    private fun content() = words(shell("find /sdcard/RetroArch/saves/Snes9x -name Star*.srm -exec cat {} +").toByteArray())

    /** RetroArch ran once, as on the console of a player: it wrote its
     *  settings. Then the core is put where it downloads its own. */
    private fun retroArch(core: Boolean) {
        shell("pm uninstall $RETRO")
        shell("pm install -g /data/local/tmp/real-retroarch.apk").let { assertTrue(it, "Success" in it) }
        shell("appops set $RETRO READ_EXTERNAL_STORAGE allow")
        shell("appops set $RETRO WRITE_EXTERNAL_STORAGE allow")
        am("start -W -n $RETRO/com.retroarch.browser.mainmenu.MainMenuActivity")
        eventually("the settings of RetroArch", 120) {
            true.takeIf { "retroarch.cfg" in shell("su 0 ls /data/media/0/Android/data/$RETRO/files") }
        }
        runCatching {
            eventually("its files unpacked", 90) {
                true.takeIf { Regex("bundle_assets_extract_last_version = \"[1-9]").containsMatchIn(shell("su 0 cat /data/media/0/Android/data/$RETRO/files/retroarch.cfg")) }
            }
        }
        shell("screencap -p /sdcard/SyncSaveScreens/retroarch-first.png")
        am("force-stop $RETRO")
        if (!core) return
        val cores = "/data/data/$RETRO/cores"
        val uid = app.packageManager.getApplicationInfo(RETRO, 0).uid
        val at = "$cores/snes9x_libretro_android.so"
        shell("su 0 mkdir -p $cores")
        shell("su 0 cp /data/local/tmp/trial_core.so $at")
        shell("su 0 chown -R $uid:$uid $cores")
        shell("su 0 chmod -R 755 $cores")
        shell("su 0 restorecon -R $cores")
        assertTrue(shell("su 0 ls $cores"), "snes9x" in shell("su 0 ls $cores"))
    }

    private fun linked() {
        openFolder("retroarch")
        pad("pick")
        openDevice()
        pickFolder("RetroArch")
        awaitGames("retroarch")
        pad("show")
        pad("pick")
        pickFolder()
        await("the games recognised", 60) { m -> !m.scanning && m.folders[0].games.isNotEmpty() && m.folders[0].games.all { it.status == "known" } }
        pad("done")
        synced()
        // The picker of Android showed its folders, which woke it.
        am("force-stop $RETRO")
    }

    private fun start() {
        assumeTrue("RetroArch is fetched for one version of Android", "real-retroarch.apk" in shell("ls /data/local/tmp"))
        startWithThePc()
    }

    @Test
    fun a_theGameChosenRuns() {
        start()
        retroArch(core = true)
        store("retroarch", "saves", "RetroArch")
        store("retroarch", "games", "Roms")
        linked()
        host("play", "case" to "retroarch", "words" to "level 8, on the PC")
        shell("logcat -c")
        openGame("Star Runner")
        awaitText(text("android.saves.play"))
        pad(currentSave())
        awaitEmulator(RETRO, 60)
        try {
            eventually("the game running", 90) { true.takeIf { told("save").isNotEmpty() } }
        } finally {
            shell("screencap -p /sdcard/SyncSaveScreens/jeu-direct-retroarch-jeu.png")
        }
        assertEquals(listOf("/storage/emulated/0/Roms/snes/Star Runner.sfc"), told("game"))
        assertEquals("the save it read", listOf("level 8, on the PC"), told("save"))
        assertEquals("level 8, on the PC", content())
        report("vrai RetroArch 1.22.2 : « Star Runner » s'ouvre avec le cœur de sa sauvegarde, et la lit dans RetroArch/saves/Snes9x")

        // It runs now, perhaps with a game not saved: it is not told to open
        // another one, and the page says so.
        open()
        synced()
        openGame("Star Runner")
        awaitText(text("android.open.before", "name" to "RetroArch", "game" to "Star Runner"))
        pad(currentSave())
        awaitEmulator(RETRO, 60)
        SystemClock.sleep(3_000)
        assertEquals("the game was left", emptyList<String>(), told("left"))
        assertEquals("opened once", 1, told("game").size)
        am("force-stop $RETRO")
        report("vrai RetroArch 1.22.2 : déjà ouvert, il garde son jeu, et l'écran l'a dit avant")
    }

    /** The core went away: RetroArch leaves, or stays on its menu. SyncSave
     *  never shows its home screen as if the game had been played. */
    @Test
    fun b_theCoreIsMissing() {
        start()
        retroArch(core = false)
        store("retroarch", "saves", "RetroArch")
        store("retroarch", "games", "Roms")
        linked()
        openGame("Star Runner")
        pad(currentSave())
        SystemClock.sleep(15_000)
        shell("screencap -p /sdcard/SyncSaveScreens/jeu-direct-retroarch-sans-coeur.png")
        val log = shell("logcat -d -v brief -s RetroArch:*").lines().takeLast(40).joinToString("\n")
        android.util.Log.i("SyncSaveTrial", "without the core, on ${device.currentPackageName}:\n$log")
        if (device.currentPackageName == RETRO) return report("vrai RetroArch 1.22.2 : cœur absent, il reste ouvert")
        await("what to do", 30) { it.gate?.step == Step.LIST }
        awaitText(text("android.open.title"))
        report("vrai RetroArch 1.22.2 : cœur absent, il se ferme, et SyncSave dit quoi faire")
    }

    @Test
    fun c_gone() {
        shell("pm uninstall $RETRO")
        assertFalse(runCatching { app.packageManager.getPackageInfo(RETRO, PackageManager.GET_ACTIVITIES) }.isSuccess)
    }
}
