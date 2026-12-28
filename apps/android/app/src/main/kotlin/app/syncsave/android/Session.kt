package app.syncsave.android

import android.content.Context
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import app.syncsave.core.mobile.Account
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.AppConfig
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Pairing
import java.util.concurrent.Executors

enum class Screen { LOADING, WELCOME, PAIR, HOME, SETTINGS, RENAME, ACCOUNT, UNPAIR, ABOUT, EMULATORS, FOLDER, GAMES, GAME }

/** What the screen shows. Texts are keys of the message catalogue. */
data class Model(
    val screen: Screen = Screen.LOADING,
    /** A call to the Service is in progress; it ends within 10 s. */
    val busy: Boolean = false,
    val problem: String? = null,
    val notice: String? = null,
    val linked: Boolean = false,
    val name: String = "",
    val licence: String = "android.licence.unknown",
    val licenceDays: Long = 0,
    val licencePaused: Boolean = false,
    /** The pairing code, null when none can be used. */
    val code: String? = null,
    /** The single-use link to the web account space. */
    val link: String? = null,
    /** The name being typed. */
    val draft: String = "",
    val capitals: Boolean = true,
    /** The folders of the games are being read; the screens stay usable. */
    val scanning: Boolean = false,
    /** The emulators linked, and those of the catalogue. */
    val folders: List<Linked> = emptyList(),
    val emulators: List<Emulator> = emptyList(),
    /** Those that are not installed show too. */
    val others: Boolean = false,
    /** The emulator of the screen, the folder asked for, and the game. */
    val app: String = "",
    val role: String = Mobile.RoleSaves,
    val game: Game? = null,
) {
    val emulator: Emulator? get() = emulators.find { it.id == app }
    val linkedApp: Linked? get() = folders.find { it.id == app }
}

/** The state of the application: it asks the Core, which decides, and tells
 *  the activity what to show. Everything but the calls to the Core runs on
 *  the main thread. Nothing here is logged. */
class Session(context: Context, private val config: () -> AppConfig) {
    private val prefs = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    @Volatile private var core: App? = null

    /** Number of the last call: the answer of an older one is dropped. */
    @Volatile private var turn = 0
    private var visible = false
    private var pairAtStart = false
    private var retry: () -> Unit = {}
    private val poll = Runnable { pollPairing() }
    private val folders = Folders(context)

    /** The folders are to be read when nothing else goes on. */
    private var stale = false

    /** The folder chosen while the application was starting again. */
    private var picked: Triple<String, String, Uri>? = null

    var model = Model()
        private set
    var listener: ((Model) -> Unit)? = null

    /** When the code expires, on the clock of SystemClock.elapsedRealtime. */
    var codeDeadline = 0L
        private set
    var pairUrl = ""
        private set
    var pairPlace = ""
        private set

    init {
        open()
    }

    private fun show(next: Model) {
        if (next == model) return
        model = next
        listener?.invoke(next)
    }

    /** Runs work on the Core, then its answer, unless the player left. */
    private fun <T> call(work: (App) -> T, answer: (T) -> Unit) {
        main.removeCallbacks(poll)
        val mine = ++turn
        core?.interrupt()
        if (model.scanning) show(model.copy(scanning = false))
        worker.execute {
            if (mine != turn) return@execute
            val result = runCatching { work(core ?: App(config()).also { core = it }) }
            main.post {
                if (mine != turn) return@post
                result.fold(answer) {
                    stale = false
                    show(model.copy(busy = false, scanning = false, problem = "android.error.generic"))
                }
                if (mine == turn && stale && model.linked) scan()
            }
        }
    }

    private fun open() {
        retry = ::open
        show(model.copy(busy = true, problem = null))
        call({
            // Only the measure of the first synchronisation: never a reason
            // not to open.
            runCatching { it.firstLaunch() }
            pairUrl = it.pairURL()
            pairPlace = it.pairPlace()
            it.account() to folders.emulators(it)
        }) { (it, emulators) ->
            show(model.copy(emulators = emulators, folders = emulators.filter { e -> folders.linked(e.id) }.map { e -> Linked(e.id) }))
            if (it.problem.isNotEmpty()) {
                show(model.copy(busy = false, problem = it.problem))
            } else if (it.linked) {
                home(it)
                val chosen = picked
                picked = null
                if (chosen != null) {
                    show(model.copy(screen = Screen.FOLDER, app = chosen.first, role = chosen.second))
                    chosen(chosen.third)
                } else {
                    stale = folders.any()
                    if (stale) scan(::refresh) else refresh()
                }
            } else {
                show(blank(Screen.WELCOME))
                if (pairAtStart) join()
            }
        }
    }

    private fun Model.with(a: Account): Model {
        if (a.deviceName.isNotEmpty()) prefs.edit().putString("name", a.deviceName).apply()
        return copy(
            linked = a.linked, name = prefs.getString("name", null).orEmpty(),
            licence = a.licence, licenceDays = a.licenceDays, licencePaused = a.licencePaused,
        )
    }

    private fun home(a: Account, notice: String? = null) =
        show(blank(Screen.HOME).copy(notice = notice, capitals = model.capitals).with(a))

    /** A screen that keeps what is known of the folders only. */
    private fun blank(screen: Screen) = Model(screen, emulators = model.emulators, folders = model.folders)

    /** The activity shows: what waited goes on. */
    fun started(wasPairing: Boolean) {
        visible = true
        when (model.screen) {
            Screen.LOADING -> pairAtStart = wasPairing
            Screen.PAIR -> if (!model.busy) pollPairing()
            Screen.HOME -> if (!model.busy && !model.scanning) {
                stale = folders.any() // a game may have been played meanwhile
                refresh()
            }
            else -> {}
        }
    }

    fun stopped() {
        visible = false
        main.removeCallbacks(poll)
    }

    fun retry() {
        if (!model.busy) retry.invoke()
    }

    // The account.

    fun create() {
        if (model.busy) return
        retry = ::create
        show(model.copy(busy = true, problem = null, notice = null))
        call({ it.create() }) {
            if (it.linked) {
                home(it, "console.linked")
                refresh()
            } else {
                show(model.copy(busy = false, problem = it.problem))
            }
        }
    }

    /** Asks the Service for the state of this device and its licence; said
     *  when the player asked. */
    fun refresh(asked: Boolean = false) {
        retry = { refresh(true) }
        if (asked) show(model.copy(busy = true, problem = null, notice = null))
        call({ it.refresh() }) {
            when {
                it.removed || !it.linked -> show(blank(Screen.WELCOME).copy(notice = "android.removed"))
                it.problem.isNotEmpty() -> show(model.with(it).copy(busy = false, problem = it.problem))
                else -> show(
                    model.with(it).copy(busy = false, problem = null, notice = if (asked) "android.home.checked" else model.notice),
                )
            }
        }
    }

    fun unpair() {
        if (model.busy) return
        retry = ::unpair
        show(model.copy(busy = true, problem = null))
        call({ it.unpair() }) {
            if (it.problem.isEmpty()) {
                prefs.edit().remove("name").apply()
                show(blank(Screen.WELCOME).copy(notice = "android.unpaired"))
            } else {
                val offline = it.problem == "android.error.offline"
                show(model.copy(busy = false, problem = if (offline) "console.unpair.offline" else it.problem))
            }
        }
    }

    // The pairing.

    fun join() {
        if (model.busy) return
        retry = ::join
        show(blank(Screen.PAIR).copy(busy = true))
        call({ it.join() }, ::paired)
    }

    private fun pollPairing() {
        if (visible && model.screen == Screen.PAIR) call({ it.pollJoin() }, ::paired)
    }

    private fun paired(p: Pairing) {
        val known = model.code != null
        when {
            p.linked -> {
                show(blank(Screen.HOME).copy(linked = true, name = p.deviceName, notice = "console.linked"))
                prefs.edit().putString("name", p.deviceName).apply()
                refresh()
            }
            p.problem.isNotEmpty() -> {
                // The code still holds until it expires; the wait goes on.
                val valid = known && SystemClock.elapsedRealtime() < codeDeadline
                show(model.copy(busy = false, problem = p.problem, code = model.code.takeIf { valid }))
                // Any other refusal waits for the player.
                if (visible && p.problem == "android.error.offline") main.postDelayed(poll, POLL_AFTER_FAILURE)
            }
            p.code.isEmpty() -> {
                // The Core has no pairing in progress.
                show(model.copy(busy = false))
                join()
            }
            else -> {
                codeDeadline = SystemClock.elapsedRealtime() + p.expiresInMS
                retry = ::pollPairing
                show(model.copy(busy = false, problem = null, code = p.code))
                if (visible) main.postDelayed(poll, POLL_EVERY)
            }
        }
    }

    /** The answer of the call left behind may have linked or unlinked this
     *  device: the Core says. */
    private fun settle(work: (App) -> Unit = {}) = call({ work(it); it.account() }) {
        if (it.linked && !model.linked) home(it, "console.linked")
        if (!it.linked && model.linked) show(blank(Screen.WELCOME))
    }

    // The folders of the games (story 10.4).

    /** Reads the folders linked, while the screens stay usable. */
    fun scan(then: () -> Unit = {}) {
        if (!folders.any()) {
            stale = false
            return then()
        }
        stale = true
        retry = { scan() }
        call({ core -> folders.emulators(core).let { it to folders.scan(core, it) } }) { (emulators, result) ->
            stale = false
            val (linked, problem) = result
            show(
                if (problem != null) model.copy(scanning = false, emulators = emulators, problem = problem)
                else model.copy(scanning = false, emulators = emulators, folders = linked, game = null),
            )
            then()
        }
        show(model.copy(scanning = true, notice = null))
    }

    /** The games read so far by the scan in progress. */
    fun readGames(): Long = core?.readGames() ?: 0

    fun stopScan() {
        if (!model.scanning) return
        turn++
        stale = false
        core?.interrupt()
        show(model.copy(scanning = false, notice = Mobile.ProblemStopped))
    }

    /** The emulators installed now. */
    fun emulators() {
        if (model.busy) return
        show(model.copy(screen = Screen.EMULATORS, busy = true, problem = null, notice = null))
        call({ folders.emulators(it) }) { found ->
            show(model.copy(busy = false, emulators = found, others = found.none { it.installed != null }))
        }
    }

    /** Shows a state of the folders, for the pictures of the tests. */
    internal fun preview(l: Linked) = show(model.copy(folders = listOf(l)))

    fun others() = show(model.copy(others = true))

    /** An emulator: its games once linked, else its folder to choose. */
    fun emulator(id: String) {
        val linked = model.folders.any { it.id == id }
        show(model.copy(screen = if (linked) Screen.GAMES else Screen.FOLDER, app = id, role = Mobile.RoleSaves, problem = null, notice = null))
    }

    fun folder(role: String) = show(model.copy(screen = Screen.FOLDER, role = role, problem = null, notice = null))

    fun picker() = folders.picker(requireNotNull(model.emulator), model.role)

    /** The folder chosen in the picker of Android; app and role come from the
     *  activity, which may outlive this session. */
    fun picked(app: String, role: String, uri: Uri) {
        if (model.screen == Screen.LOADING) {
            picked = Triple(app, role, uri)
            return
        }
        show(model.copy(screen = Screen.FOLDER, app = app, role = role))
        chosen(uri)
    }

    private fun chosen(uri: Uri) {
        val emulator = model.emulator ?: return
        val role = model.role
        stale = false
        show(model.copy(busy = true, problem = null, notice = null))
        call({ folders.choose(it, emulator, role, uri) }) { problem ->
            if (problem != null) {
                stale = folders.any() && model.folders.any { !it.read }
                show(model.copy(busy = false, problem = problem))
            } else {
                val linked = model.folders.filter { it.id != emulator.id } + Linked(emulator.id)
                stale = true
                show(model.copy(screen = Screen.GAMES, busy = false, folders = linked.sortedBy { l -> model.emulators.indexOfFirst { it.id == l.id } }))
            }
        }
    }

    fun game(g: Game) = show(model.copy(screen = Screen.GAME, game = g, problem = null, notice = null))

    /** Runs a choice of the player, then reads the folders again. */
    private fun choice(work: (App) -> String) {
        if (model.busy) return
        retry = { choice(work) }
        show(model.copy(busy = true, problem = null, notice = null))
        call(work) { problem ->
            stale = problem.isEmpty()
            show(
                if (problem.isEmpty()) model.copy(screen = Screen.GAMES, busy = false)
                else model.copy(busy = false, problem = problem),
            )
        }
    }

    fun profile(p: Profile) = choice { it.chooseProfile(p.adapter, p.id) }
    fun confirm(g: Game) = choice { it.confirm(g.system, g.ref) }
    fun ignore(g: Game) = choice { it.ignore(g.system, g.ref) }
    fun unignore(g: Game) = choice { it.unignore(g.system, g.ref) }

    fun problem(key: String) = show(model.copy(problem = key))

    // The settings.

    fun open(screen: Screen) {
        if (model.busy) return
        val name = if (screen == Screen.RENAME) model.name else ""
        show(model.copy(screen = screen, problem = null, notice = null, link = null, draft = name))
        if (screen == Screen.ACCOUNT) accountLink()
    }

    private fun accountLink() {
        retry = ::accountLink
        show(model.copy(busy = true, problem = null))
        call({ it.accountLink() }) {
            show(model.copy(busy = false, link = it.url.ifEmpty { null }, problem = it.problem.ifEmpty { null }))
        }
    }

    fun notice(key: String) = show(model.copy(notice = key))

    fun type(text: String) {
        if (!model.busy && model.draft.codePointCount(0, model.draft.length) < MAX_NAME) {
            show(model.copy(draft = model.draft + text, problem = null))
        }
    }

    fun erase() {
        val d = model.draft
        if (!model.busy && d.isNotEmpty()) show(model.copy(draft = d.substring(0, d.offsetByCodePoints(d.length, -1)), problem = null))
    }

    fun capitals() = show(model.copy(capitals = !model.capitals))

    fun rename() {
        if (model.busy) return
        retry = ::rename
        show(model.copy(busy = true, problem = null))
        val name = model.draft
        call({ it.rename(name) }) {
            if (it.problem.isEmpty()) {
                show(model.with(it).copy(screen = Screen.SETTINGS, busy = false, notice = "android.rename.done"))
            } else {
                show(model.copy(busy = false, problem = it.problem))
            }
        }
    }

    /** Goes back one screen; false on the first one. */
    fun back(): Boolean {
        val left = model
        when (left.screen) {
            Screen.LOADING, Screen.WELCOME, Screen.HOME -> return false
            Screen.PAIR -> {
                show(blank(Screen.WELCOME))
                settle { it.cancelJoin() }
            }
            Screen.SETTINGS, Screen.EMULATORS, Screen.GAMES -> show(left.copy(screen = Screen.HOME, busy = false, problem = null, notice = null))
            Screen.FOLDER, Screen.GAME -> {
                val to = if (left.linkedApp != null) Screen.GAMES else Screen.EMULATORS
                show(left.copy(screen = to, busy = false, problem = null, notice = null, game = null))
                if (left.busy) {
                    stale = folders.any()
                    settle()
                }
            }
            else -> {
                show(left.copy(screen = Screen.SETTINGS, busy = false, problem = null, notice = null, link = null))
                if (left.busy) settle()
            }
        }
        return true
    }

    companion object {
        const val POLL_EVERY = 2_000L
        const val POLL_AFTER_FAILURE = 5_000L
        const val MAX_NAME = 64
    }
}
