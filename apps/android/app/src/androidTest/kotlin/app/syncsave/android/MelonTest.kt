package app.syncsave.android

import android.content.Intent
import android.os.Build
import android.os.SystemClock
import android.system.Os
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiObject2
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import java.util.regex.Pattern

/** "Play" with the melonDS that players have: version 2.0.1, as its author
 *  published it (apps/android/ci/real-emulators.sh), and invented games. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class MelonTest : WithThePc() {
    private val private = "/data/media/0/Android/data/$MELON/files"

    private fun click(what: Pattern, seconds: Int = 30): UiObject2 {
        val found = eventually("$what", seconds) { device.findObject(By.text(what).enabled(true)) }
        found.click()
        SystemClock.sleep(1_000)
        return found
    }

    private fun named(text: String) = Pattern.compile(Pattern.quote(text), Pattern.CASE_INSENSITIVE)

    /** The player tells melonDS where the games are, in its first screen. `game`
     *  begins the name of one that shows: a long list may not show its top. */
    private fun chooseGames(vararg path: String, game: String, atLeast: Int = 1) {
        shell("pm install /data/local/tmp/real-melonds.apk").let { assertTrue(it, "Success" in it) }
        // The picker of Android comes back where this application left it.
        for (name in listOf("com.android.documentsui", "com.google.android.documentsui")) shell("pm clear $name")
        am("start -W -n $LIST")
        click(named("Set ROM directory"))
        val picker = eventually("the picker", 30) { device.currentPackageName?.takeIf { it.contains("documentsui") } }
        SystemClock.sleep(1_500)
        if (device.findObject(By.pkg(picker).text(path[0])) == null) {
            openDevice()
        }
        for (name in path) click(named(name))
        eventually("the end of the picker", 60) {
            val button = device.findObject(By.text(named("allow")).enabled(true)) ?: device.findObject(By.text(named("use this folder")).enabled(true))
            runCatching { button?.click() } // the screen may change under it
            SystemClock.sleep(700)
            true.takeIf { device.currentPackageName == MELON }
        }
        eventually("$game in the list of melonDS", 60) { device.findObject(By.pkg(MELON).textStartsWith(game)) }
        eventually("its list kept", 30) { true.takeIf { list().size >= atLeast } }
        am("force-stop $MELON")
    }

    /** What melonDS keeps of its games: the emulators of the CI let a test read
     *  it. */
    private fun list(): List<JSONObject> = runCatching {
        JSONArray(shell("su 0 cat /data/data/$MELON/files/rom_data.json")).let { a -> (0 until a.length()).map(a::getJSONObject) }
    }.getOrDefault(emptyList())

    /** The games that melonDS counted time in: those that ran. */
    private fun played() = list().filter { it.optLong("totalPlayTime") > 0 }.map { it.getString("fileName") }

    /** What SyncSave starts for Comet Quest. */
    private fun openDirectly(e: Emulator = onMain { app.session.model.emulators.first { it.id == "melonds" } }) {
        val game = Ready.of(app.contentResolver.openFileDescriptor(document("melonds", "nds/Comet Quest.nds"), "r")!!, "")
        app.startActivities(Opener(app).intents(e, app.packageManager.getLaunchIntentForPackage(MELON)!!, game, under = Build.VERSION.SDK_INT >= 31)!!)
    }

    /** Writes the list of melonDS, closed: every game was played, Comet Quest
     *  is the last one, or is not known yet. */
    private fun rewrite(list: List<JSONObject>, known: Boolean = true) {
        val (comet, others) = list.partition { it.getString("fileName") == "Comet Quest.nds" }
        val file = java.io.File(app.cacheDir, "rom_data.json")
        file.writeText(JSONArray(others.map { JSONObject("$it").put("totalPlayTime", 60_000) } + if (known) comet.map { JSONObject("$it").put("totalPlayTime", 60_000) } else emptyList()).toString())
        shell("su 0 cp ${file.path} /data/data/$MELON/files/rom_data.json")
    }

    /** Where melonDS died, "" while it lives: its first own frames. */
    private fun died(): String {
        val lines = shell("logcat -b crash -d -v raw").lines()
        val at = lines.indexOfFirst { "Exception" in it && "shell-induced" !in it }
        return if (at < 0) "" else lines.drop(at).take(9).joinToString(" | ") { it.trim() }
    }

    /** Opens Comet Quest from a closed melonDS; what came of it. */
    private fun fromCold(games: List<JSONObject>, start: () -> Unit): String {
        am("force-stop $MELON")
        SystemClock.sleep(1_500)
        rewrite(games)
        shell("logcat -b crash -c")
        open()
        start()
        for (i in 1..40) {
            SystemClock.sleep(500)
            died().let { if (it.isNotEmpty()) return "died: $it" }
            val ran = list().filter { it.optLong("totalPlayTime") > 60_000 }.map { it.getString("fileName") }
            if (ran.isNotEmpty()) return if (ran == listOf("Comet Quest.nds")) "opened" else "opened $ran"
        }
        return "nothing"
    }

    private fun privateSaves() = shell("su 0 ls $private").lines().any { it.trim() == "saves" }

    private fun picture(name: String) {
        SystemClock.sleep(1_000)
        shell("screencap -p /sdcard/SyncSaveScreens/jeu-direct-$name.png")
    }

    private fun linked() {
        link("melonds")
        pad("done")
        synced()
    }

    /** The game chosen runs, on the save beside it that came from the PC. */
    @Test
    fun a_theGameChosenRuns() {
        startWithThePc()
        store("melonds", "saves", "Roms")
        chooseGames("Roms", "nds", game = "Comet Quest")
        assertEquals("nothing ran yet", emptyList<String>(), played())
        linked()
        host("play", "case" to "melonds", "words" to "level 8, on the PC")
        openGame("Comet Quest")
        awaitText(text("android.saves.play"))
        pad("play")
        awaitEmulator(MELON, 60)
        picture("melonds-jeu")
        try {
            eventually("the game running", 60) { true.takeIf { "Comet Quest.nds" in played() } }
        } catch (e: AssertionError) {
            throw AssertionError("on the screen: ${device.findObjects(By.pkg(MELON)).mapNotNull { runCatching { it.text }.getOrNull() }}, list ${list()}", e)
        }
        assertEquals("only the one chosen", listOf("Comet Quest.nds"), played())
        val path = app.contentResolver.openFileDescriptor(document("melonds", "nds/Comet Quest.nds"), "r")!!.use { Os.readlink("/proc/self/fd/${it.fd}") }
        report("vrai melonDS 2.0.1 : « Comet Quest » tourne, et lui seul ; chemin du fichier : $path")
        assertTrue("its save is in the private folder", !privateSaves())
        assertEquals("level 8, on the PC", saved("melonds", DS_SAVE))

        // Which save it takes: without one, melonDS begins it where it looks
        // for it.
        am("force-stop $MELON")
        SystemClock.sleep(2_000)
        assertTrue("melonDS starts again once closed", stopped(MELON))
        shell("find /sdcard/Roms/nds -name Comet*.sav -delete")
        open()
        val e = onMain { app.session.model.emulators.first { it.id == "melonds" } }
        openDirectly(e)
        try {
            eventually("the save begun beside the game", 60) { true.takeIf { "Comet Quest.sav" in shell("ls /sdcard/Roms/nds") } }
        } catch (e: AssertionError) {
            shell("screencap -p /sdcard/SyncSaveScreens/failed-melonds-sav.png")
            val texts = device.findObjects(By.pkg(MELON)).mapNotNull { o -> runCatching { o.text }.getOrNull() }
            throw AssertionError("on ${device.currentPackageName}: $texts; folder ${shell("ls -la /sdcard/Roms/nds")}; private ${shell("su 0 ls $private")}; log ${shell("logcat -d -t 400 *:W").lines().filter { l -> "melon" in l.lowercase() || "Sram" in l }.takeLast(25)}", e)
        }
        assertFalse("its save is in the private folder", privateSaves())
        am("force-stop $MELON")
        report("vrai melonDS 2.0.1 : la sauvegarde qu'il prend est celle à côté du jeu, rien dans son dossier privé")
    }

    /** As on the console of a player: melonDS closed, many games already played,
     *  the one asked for at the end of its list, and its folder of games above
     *  the one SyncSave was given. By the extra PATH, melonDS reads its list
     *  while it fills it, and dies. */
    @Test
    fun c_gamesAlreadyPlayed() {
        startWithThePc()
        store("melonds", "saves", "Roms")
        for (i in 10..29) shell("find /sdcard/Roms/nds -maxdepth 1 -name Never*.nds -exec cp {} /sdcard/Roms/nds/Aaa$i.nds ;")
        chooseGames("Roms", game = "Aaa", atLeast = 24)
        val games = list()
        linked()
        val byPath = (1..6).map {
            fromCold(games) {
                app.startActivity(
                    Intent("$MELON.LAUNCH_ROM").setClassName(MELON, MELON_GAME.substringAfter('/')).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                        .putExtra("PATH", "/storage/emulated/0/Roms/nds/Comet Quest.nds"),
                )
            }
        }
        report("vrai melonDS 2.0.1, ${games.size} jeux déjà joués, à froid, par PATH : ${byPath.groupingBy { it }.eachCount()}")
        // What melonDS does by itself, opened on its list.
        val alone = (1..15).map {
            am("force-stop $MELON")
            rewrite(games)
            shell("logcat -b crash -c")
            am("start -W -n $LIST")
            SystemClock.sleep(4_000)
            died().ifEmpty { "alive" }
        }
        report("vrai melonDS 2.0.1, ${games.size} jeux déjà joués, à froid, ouvert sur sa liste : ${alone.groupingBy { it }.eachCount()}")
        val byName = (1..25).map { fromCold(games) { openDirectly() } }
        report("vrai melonDS 2.0.1, ${games.size} jeux déjà joués, à froid, par l'adresse de SyncSave : ${byName.groupingBy { it }.eachCount()}, dans l'ordre ${byName.map { it.take(6) }}")
        assertEquals(List(25) { "opened" }, byName)
        assertFalse("a save in the private folder", privateSaves())

        // In its folder, but not in its list yet: a game just copied there.
        // melonDS reads its folder as it starts: it says that it does not find
        // the game, or has found it by then and opens its own entry, which alone
        // counts the time played. Never the address it was given.
        am("force-stop $MELON")
        rewrite(games, known = false)
        open()
        openDirectly()
        val came = eventually("melonDS says it, or opens its own entry", 60) {
            when {
                device.findObject(By.pkg(MELON).text("Could not find ROM")) != null -> "melonDS dit qu'il ne le trouve pas"
                "Comet Quest.nds" in played() -> "melonDS l'a trouvé entre-temps et ouvre le sien"
                else -> null
            }
        }
        SystemClock.sleep(5_000)
        assertFalse("a save in the private folder", privateSaves())
        assertEquals("the folder", 1, shell("ls /sdcard/Roms/nds").lines().count { it.startsWith("Comet Quest.sav") })
        am("force-stop $MELON")
        report("vrai melonDS 2.0.1 : un jeu de son dossier absent de sa liste : $came ; rien dans son dossier privé")
        assertTrue("PATH did not show the defect: $byPath", byPath.any { it.startsWith("died") && "ConcurrentModification" in it })
    }

    /** The trap: a game out of the list of melonDS. Given ours, melonDS
     *  says that it does not find it, and puts no save anywhere; given the
     *  address of its file, it opens it on a save of its private folder. */
    @Test
    fun b_aGameOutOfItsList() {
        startWithThePc()
        store("melonds", "saves", "Roms")
        // app.sh keeps "Deep Cave" for the journal: no test may look for it.
        shell("find /sdcard/Roms/nds -maxdepth 1 -name Never*.nds -exec cp {} /sdcard/Roms/nds/more ;")
        chooseGames("Roms", "nds", "more", game = "Never Played")
        linked()
        val before = state("Roms")
        playGame()
        awaitEmulator(MELON, 60)
        eventually("melonDS says it", 60) { device.findObject(By.pkg(MELON).text("Could not find ROM")) }
        picture("melonds-inconnu")
        click(named("ok"))
        // Without the usage access, Android 11 has no list under the game.
        if (Build.VERSION.SDK_INT >= 31) eventually("its list", 30) { device.findObject(By.pkg(MELON).text("Never Played")) }
        else eventually("SyncSave again", 30) { true.takeIf { device.currentPackageName == app.packageName } }
        assertEquals(emptyList<String>(), played())
        assertFalse("a save in the private folder", privateSaves())
        assertEquals("the folder changed", before, state("Roms"))

        // The same game by the address of its file, which SyncSave never gives:
        // this test would see the trap.
        am("force-stop $MELON")
        open()
        app.startActivity(
            Intent("$MELON.LAUNCH_ROM").setClassName(MELON, MELON_GAME.substringAfter('/')).setData(document("melonds", "nds/Comet Quest.nds"))
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION),
        )
        eventually("the private folder of saves", 60) { true.takeIf { privateSaves() } }
        am("force-stop $MELON")
        report("vrai melonDS 2.0.1 : un jeu inconnu est refusé et rien n'est écrit ; par l'adresse du fichier, sa sauvegarde irait dans le dossier privé")
    }
}
