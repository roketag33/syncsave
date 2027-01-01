package app.syncsave.android

import android.net.Uri
import android.os.SystemClock
import app.syncsave.core.mobile.Mobile
import org.junit.After
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/** Pictures of who plays, the games and the saves, as a family may have them:
 *  no text is cut, whatever the names. */
@RunWith(Parameterized::class)
class PathScreensTest(private val size: String, private val density: Int) {
    @After
    fun restore() {
        shell("wm size reset")
        shell("wm density reset")
    }

    private val hour = 3_600_000L
    private val long = "The one where we never use a sword nor a shield until the end"
    private val people = listOf("Léo", "Zoé", "Papa", "Maman", "Inès", "Maximilien-Alexandre", "Jo", "Grand-père de la montagne")
    private val melon = Emulator("melonds", "melonDS", "", "", "me.magnum.melonds", emptyList(), emptyList(), emptyList(), Start(Uri.EMPTY), Start(Uri.EMPTY), true)

    /** Its games do not open by themselves. */
    private val snes = melon.copy(id = "snes9x-ex", name = "Snes9x EX+")

    private fun save(i: Int, name: String, ago: Long, here: Boolean = true, started: Boolean = true) = Playthrough(
        if (i == 0) "main" else "save$i", name, i == 0, started, if (ago < 0) 0 else System.currentTimeMillis() - ago, if (here) "Retroid" else "PC du salon", here,
    )

    private fun game(name: String, saves: List<Playthrough>, state: String = "up_to_date") = Game(
        "nds", name, name, "known", "", emptyMap(), name, emptyList(), state,
        if (state == "conflict") "android.state.conflict" else "android.state.ok", if (state == "conflict") "android.why.conflict" else "android.why.ok",
        adapter = "melonds", title = name, playthroughs = saves, holds = "main", opens = true,
    )

    private fun show(name: String, language: String, change: (Model) -> Model) {
        onMain {
            app.session.preview { Model() }
            app.session.preview {
                change(Model(
                    linked = true, licence = "android.licence.trial_other", licenceDays = 12, emulators = listOf(melon), app = "melonds",
                    players = listOf(Player("main", "Léo"), Player("p1", "Zoé", 1)), player = "main",
                ))
            }
        }
        picture("parcours-$size-$language-$name")
    }

    @Test
    fun everyScreen() {
        fresh()
        install("melonds") // its games open by themselves
        shell("wm size $size")
        shell("wm density $density")
        SystemClock.sleep(2_000)
        val three = listOf(save(0, "Sans mourir", 20 * hour), save(1, "100 %", 29 * 24 * hour, here = false), save(2, "Avec les enfants", -1, started = false))
        val twenty = (0 until 20).map { save(it, if (it == 3) long else "Essai ${it + 1}", it * 30 * hour, here = it % 2 == 0) }
        val quest = game("Comet Quest", three)
        val list = listOf(
            quest, game("Star Runner", listOf(save(0, "", 3 * 24 * hour, here = false))), game("Lost Island", three.take(2), "conflict"),
            game("The Very Long Adventure of the Little Comet and its Friends", listOf(save(0, long, hour))),
        )
        val linked = { games: List<Game> -> listOf(Linked("melonds", true, games = games)) }
        // The first picture after a change of size may still be the old screen.
        show("1-players-1", "fr") { it.copy(screen = Screen.LOADING) }
        SystemClock.sleep(3_000)
        for (language in listOf("fr", "en", "es")) {
            onMain { Texts(app).language = language }
            for (n in listOf(1, 2, 8)) show("1-players-$n", language) { m ->
                m.copy(screen = Screen.PLAYERS, folders = linked(list), players = people.take(n).mapIndexed { i, name -> Player(if (i == 0) "main" else "p$i", if (n == 1) "" else name, i) })
            }
            show("1-players-which", language) { it.copy(screen = Screen.PLAYERS, folders = linked(list), renaming = true) }
            show("2-games", language) { it.copy(screen = Screen.HOME, folders = linked(list)) }
            show("2-games-long", language) { it.copy(screen = Screen.HOME, folders = linked(list.take(1)), players = listOf(Player("main", "Alexandre de la grande forêt des brumes du nord", 5))) }
            show("3-saves-1", language) { it.copy(screen = Screen.HOME, folders = linked(list), game = list[1]) }
            show("3-saves", language) { it.copy(screen = Screen.HOME, folders = linked(list), game = quest) }
            for ((n, g) in listOf(quest, game(list[3].name, twenty)).withIndex()) show("3-saves-list-${n + 1}", language) {
                it.copy(screen = Screen.HOME, folders = linked(list), emulators = listOf(snes), app = snes.id, game = g.copy(opens = false))
            }
            show("3-saves-20", language) { it.copy(screen = Screen.HOME, folders = linked(list), game = game(list[3].name, twenty)) }
            show("3-saves-conflict", language) { it.copy(screen = Screen.HOME, folders = linked(list), game = list[2]) }
            show("3-saves-which", language) { it.copy(screen = Screen.HOME, folders = linked(list), game = quest, renaming = true) }
            show("4-name", language) { it.copy(screen = Screen.RENAME, naming = Naming.NEW_SAVE, draft = "Avec les enf", capitals = false, game = quest) }
            show("4-how", language) { it.copy(screen = Screen.NEW_SAVE, draft = "Avec les enfants", game = quest) }
            show("4-how-long", language) { it.copy(screen = Screen.NEW_SAVE, draft = long, game = list[3]) }
            show("6-missing", language) { it.copy(screen = Screen.HOME, folders = linked(list), missing = true) }
            val chosen = Chosen("melonds", "Comet Quest", "save1", "100 %", "Comet Quest")
            val gate = Gate("melonds", play = true, chosen = chosen, games = "Comet Quest", held = three[0])
            for ((name, g) in listOf(
                "fetch" to gate,
                "close" to gate.copy(step = Step.CLOSE, refused = Mobile.RefusedOpen),
                "conflict" to gate.copy(step = Step.CONFLICT, refused = Mobile.RefusedConflict, conflict = "melonds" to list[2]),
                "offline" to gate.copy(step = Step.HELD, refused = Mobile.RefusedOffline),
                "unsent" to gate.copy(step = Step.HELD, refused = Mobile.RefusedUnsent),
                "licence" to gate.copy(step = Step.HELD, refused = Mobile.RefusedLicence),
                "failed" to gate.copy(step = Step.HELD, refused = Mobile.RefusedFailed),
                "list" to gate.copy(step = Step.LIST),
                "list-doubt" to gate.copy(step = Step.LIST, doubt = true),
            )) show("5-play-$name", language) {
                it.copy(
                    screen = Screen.GATE, gate = g, busy = name == "fetch", folders = linked(list), game = quest,
                    emulators = listOf(if (g.doubt) melon.copy(name = "RetroArch") else melon),
                )
            }
        }
    }

    companion object {
        // The Retroid Pocket Classic, a telephone held upright, a console of
        // 4.7 inches in 750p.
        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun cases() = listOf(arrayOf("1240x1080", 320), arrayOf("1080x2280", 440), arrayOf("1334x750", 320))
    }
}
