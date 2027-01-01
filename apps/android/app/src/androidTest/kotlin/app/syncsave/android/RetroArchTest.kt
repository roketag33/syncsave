package app.syncsave.android

import android.content.pm.PackageManager
import android.os.SystemClock
import android.view.KeyEvent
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
        // Back at once: SyncSave asks, and "Back" goes on as usual.
        await("the question", 30) { it.gate?.doubt == true }
        press(KeyEvent.KEYCODE_BUTTON_B)
        await("the saves", 60) { it.screen == Screen.GAME && !it.busy && !it.scanning }
        awaitText(text("android.open.before", "name" to "RetroArch", "game" to "Star Runner"))
        pad(currentSave())
        awaitEmulator(RETRO, 60)
        SystemClock.sleep(3_000)
        assertEquals("the game was left", emptyList<String>(), told("left"))
        assertEquals("opened once", 1, told("game").size)
        am("force-stop $RETRO")
        report("vrai RetroArch 1.22.2 : déjà ouvert, il garde son jeu, et l'écran l'a dit avant")
    }

    /** The core went away: RetroArch stays on a black screen and says nothing.
     *  SyncSave does, and does not try that core again. */
    @Test
    fun b_theCoreIsMissing() {
        start()
        retroArch(core = false)
        store("retroarch", "saves", "RetroArch")
        store("retroarch", "games", "Roms")
        linked()
        openGame("Star Runner")
        awaitText(text("android.saves.play"))
        pad(currentSave())
        awaitEmulator(RETRO, 60)
        SystemClock.sleep(8_000)
        open()
        await("the question", 30) { it.gate?.doubt == true }
        awaitText(text("android.open.doubt"))
        assertEquals("close", focused())
        pad("close")
        forceStop(RETRO)
        await("the list", 30) { it.gate?.step == Step.LIST && it.gate?.doubt == false }
        awaitText(text("android.open.body", "name" to "RetroArch", "game" to "Star Runner"))
        assertEquals("list", focused())
        pad("list")
        awaitEmulator(RETRO, 60)
        SystemClock.sleep(8_000)
        shell("screencap -p /sdcard/SyncSaveScreens/jeu-direct-retroarch-sans-coeur.png")
        am("force-stop $RETRO")
        open()
        synced()
        openGame("Star Runner")
        awaitText(text("android.open.before", "name" to "RetroArch", "game" to "Star Runner"))
        report("vrai RetroArch 1.22.2 : cœur absent, il reste noir ; SyncSave le dit, aide à le fermer, ouvre sa liste, et ne réessaie plus ce cœur")
    }

    @Test
    fun c_gone() {
        shell("pm uninstall $RETRO")
        assertFalse(runCatching { app.packageManager.getPackageInfo(RETRO, PackageManager.GET_ACTIVITIES) }.isSuccess)
    }
}
