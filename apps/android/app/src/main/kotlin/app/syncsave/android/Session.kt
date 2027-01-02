package app.syncsave.android

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.os.SystemClock
import android.provider.Settings
import android.widget.Toast
import app.syncsave.core.mobile.Account
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.AppConfig
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Pairing
import app.syncsave.core.mobile.Profiles
import app.syncsave.core.mobile.Synced
import app.syncsave.core.mobile.Update
import java.util.concurrent.Executors

enum class Screen { LOADING, WELCOME, PAIR, HOME, SETTINGS, RENAME, ACCOUNT, UNPAIR, ABOUT, EMULATORS, FOLDER, GAMES, GAME, GATE, CONFLICT, NEW_SAVE, PLAYERS, UPDATE }

/** What the keyboard names. */
enum class Naming { DEVICE, PLAYER, SAVE, NEW_SAVE }

/** What stands between the player and the save received (ECR-53); LIST: the
 *  game does not open by itself, which its page did not say. */
enum class Step { FETCH, CLOSE, CONFLICT, FAILED, HELD, LIST }

/** The save the player chose to play: the emulator opens on it only. */
data class Chosen(
    val adapter: String, val title: String, val id: String, val name: String, val game: String,
    /** The player was told that the emulator opens on its list. */
    val told: Boolean = false,
)

data class Gate(
    val app: String,
    /** The emulator opens once the save is there. */
    val play: Boolean,
    val step: Step = Step.FETCH,
    /** The names of the games concerned, and the key that explains. */
    val games: String = "",
    val why: String = "",
    /** The player went to close the emulator already. */
    val asked: Boolean = false,
    /** Offer the usage access, which spares closing it. */
    val offer: Boolean = false,
    /** The first game to decide, and its emulator. */
    val conflict: Pair<String, Game>? = null,
    val chosen: Chosen? = null,
    /** Why the save chosen is not in place (Mobile.Refused...), and the one that
     *  is, null when this player has none there. */
    val refused: String = "",
    val held: Playthrough? = null,
    /** The player came back soon from an emulator that shows nothing when it
     *  cannot open a game: it is to be closed first. */
    val doubt: Boolean = false,
    /** SyncSave showed again by itself just after the game was opened. */
    val returned: Boolean = false,
)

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
    /** The only emulator there is to link: which one was not asked. */
    val only: Boolean = false,
    /** The emulator of the screen, the folder asked for, and the game. */
    val app: String = "",
    val role: String = Mobile.RoleSaves,
    val game: Game? = null,
    val gate: Gate? = null,
    /** The names of the games whose save just arrived. */
    val received: String = "",
    /** The versions of the game to decide, the synchronisation that goes on
     *  after the choice, and whether the other version is a playthrough too. */
    val sides: List<Side> = emptyList(),
    val then: Gate? = null,
    val both: Boolean = false,
    /** Who may play, and who plays on this console. */
    val players: List<Player> = emptyList(),
    val player: String = "",
    val naming: Naming = Naming.DEVICE,
    /** The player or the save the keyboard names, "" for a new one. */
    val named: String = "",
    /** The buttons of the screen name a player or a save, instead. */
    val renaming: Boolean = false,
    /** On the shelf: the outline of the game that is missing is the one chosen;
     *  the save taken, which "Play" puts in place, null for the current one; a
     *  cover is about to be removed. */
    val missing: Boolean = false,
    val taken: String? = null,
    val removing: Boolean = false,
    /** How the games look, their pictures by system and title, and what the
     *  player chose about the covers to download. */
    val look: Look = Look.CARTS,
    val images: Map<String, Images> = emptyMap(),
    val covers: Covers? = null,
    /** The covers that are missing are being downloaded, one after the other. */
    val fetching: Boolean = false,
    /** The newer version of SyncSave there is, "" when none; the update the
     *  player asked for, and what stopped it. */
    val update: String = "",
    val updating: UpdateStep = UpdateStep.ALLOW,
    val updateProblem: String? = null,
    /** Android asks the player to confirm: always before Android 12. */
    val updateAsks: Boolean = Build.VERSION.SDK_INT < 31,
) {
    val emulator: Emulator? get() = emulators.find { it.id == app }
    val linkedApp: Linked? get() = folders.find { it.id == app }

    /** The games of the player, those SyncSave follows, with their emulator. */
    val titles: List<Pair<String, Game>> get() = folders.filter { it.failure == null && it.profiles.isEmpty() }
        .flatMap { l -> l.games.filter { it.status == "known" }.map { l.id to it } }

    /** The screens that "Back" leaves SyncSave from: who plays comes first,
     *  once a folder is linked. */
    val first: Boolean get() = when (screen) {
        Screen.LOADING, Screen.WELCOME -> true
        Screen.HOME -> folders.isEmpty()
        Screen.PLAYERS -> folders.isNotEmpty() && !renaming && !busy
        else -> false
    }
}

/** The state of the application: it asks the Core, which decides, and tells
 *  the activity what to show. Everything but the calls to the Core runs on
 *  the main thread. Nothing here is logged. */
class Session(private val context: Context, private val config: () -> AppConfig) {
    private val prefs = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    @Volatile private var core: App? = null

    /** Number of the last call: the answer of an older one is dropped. */
    @Volatile private var turn = 0
    @Volatile private var visible = false
    private var pairAtStart = false
    private var retry: () -> Unit = {}
    private val poll = Runnable { pollPairing() }

    /** The network came back since the last call started: what failed without
     *  it is tried again, once per return. */
    @Volatile private var returned = false
    private val again = Runnable { reconnect() }
    private val connection = Connection(context) {
        returned = true
        main.removeCallbacks(again)
        main.postDelayed(again, SETTLE)
    }

    /** Pairing calls that failed in a row. */
    private var failures = 0
    private val closure = Closure(context)
    private val folders = Folders(context, closure)
    private val opener = Opener(context)

    /** The file of the game chosen last, for its emulator to open it. */
    private var ready: Ready? = null

    /** The game just opened by its emulator, and when. */
    private var opened: Pair<Gate, Long>? = null
    private val later = Later(context)
    private val updates = Updates(context)

    /** The updates have their own thread: a download never holds a save. */
    private val updater = Executors.newSingleThreadExecutor()

    /** Number of the last update: one given up installs nothing. */
    @Volatile private var updateTurn = 0
    private var looking = false

    /** The last update that nobody asked for. */
    private var alone = -1

    /** The folders are to be read when nothing else goes on. */
    private var stale = false

    /** A synchronisation is to run once the home screen shows, on top. */
    private var due = false
    @Volatile private var top = false
    @Volatile private var topSince = 0L

    /** The emulator opened by "Play": its saves leave when the player comes
     *  back, even in another process. */
    private var playing: String?
        get() = prefs.getString("playing", null)
        set(value) = prefs.edit().putString("playing", value).commit().let {}

    // The shelf (Shelf.kt).

    /** The game that comes first, told when SyncSave opens: a synchronisation
     *  never moves the games under the hand. */
    private var head: ShelfGame? = null
    private var headKnown = false

    /** What is still to be looked for while nothing else goes on, and when the
     *  next cover may be asked for. */
    private var picturesDue = false
    private var coversDue = false
    private var coverAt = 0L
    private val calm = Runnable { picturesNow() }

    /** What never waits for the folders, nor holds them. */
    private val aside = Executors.newSingleThreadExecutor()

    /** The covers may also come through a network the player pays for. */
    val coversAnywhere: Boolean get() = prefs.getBoolean("covers_anywhere", false)

    /** The game played last, on which the ring comes back. */
    var lastGame: String?
        get() = prefs.getString("last_game", null)
        private set(value) = prefs.edit().putString("last_game", value).apply()

    /** SyncSave was just opened: who plays is to be asked. */
    private var asks = false

    /** The folder chosen while the application was starting again. */
    private var picked: Triple<String, String, Uri>? = null

    var model = Model(
        update = if (updates.possible && updates.automatic) updates.found else "",
        look = Look.entries.find { it.name == prefs.getString("look", null) } ?: Look.CARTS,
    )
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

    private fun show(wanted: Model) {
        val next = if (drawn != null) wanted else wanted.copy(fetching = fetches(wanted))
        if (next == model) return
        model = next
        listener?.invoke(next)
        calmSoon()
    }

    /** Whether covers are to be asked for, as far as this console knows. */
    private fun fetches(m: Model) =
        coversDue && m.look == Look.COVERS && m.covers?.allowed == true && (coversAnywhere || !connection.metered)

    private fun core(): App = core ?: App(config()).also {
        it.watch(closure)
        it.shown(top)
        core = it
    }

    /** Runs work on the Core, then its answer, unless the player left. */
    private fun <T> call(work: (App) -> T, answer: (T) -> Unit) {
        main.removeCallbacks(poll)
        returned = false
        val mine = ++turn
        core?.interrupt()
        if (model.scanning) show(model.copy(scanning = false))
        worker.execute {
            if (mine != turn) return@execute
            val result = runCatching { work(core()) }
            main.post {
                if (mine != turn) return@post
                result.fold(answer) {
                    stale = false
                    due = false
                    val at = if (model.screen == Screen.GATE) atHome() else model
                    show(at.copy(busy = false, scanning = false, problem = "android.error.generic"))
                }
                if (mine != turn) return@post
                if (model.linked) next()
                // It came back during the call, too late for it.
                if (mine == turn && returned) main.postDelayed(again, SETTLE)
            }
        }
    }

    // Without the interface (story 10.5).

    @Volatile internal var inBackground = false
        private set
    internal val shows get() = visible

    /** The synchronisations made without the interface, for the tests. */
    @Volatile internal var backgroundRuns = 0
        private set

    /** Waits for what the Core does now, for the tests: another session on the
     *  same state starts after it, never beside it. */
    internal fun awaitCore(seconds: Long) {
        core?.interrupt()
        worker.submit {}.get(seconds, java.util.concurrent.TimeUnit.SECONDS)
    }

    val savesInBackground: Boolean get() = prefs.getBoolean("background", true)

    fun saveInBackground(on: Boolean) {
        prefs.edit().putBoolean("background", on).apply()
        later.arrange(on && model.linked && folders.any())
    }

    /** Plans what Android runs without the interface, as the opening does. */
    private fun plan(linked: Boolean) {
        later.arrange(linked && folders.any() && savesInBackground)
        later.arrangeUpdates(linked && updates.possible && updates.automatic)
    }

    /** After an update of SyncSave, which nobody opened yet. */
    fun planAgain(done: () -> Unit) = worker.execute {
        val linked = runCatching { core().account().linked }.getOrNull()
        main.post {
            if (linked != null) plan(linked)
            done()
        }
    }

    /** Asked by Android: synchronises on the same thread as everything else,
     *  unless the interface shows, which does it itself. done tells whether
     *  something still waits to be sent. */
    fun background(done: (Boolean) -> Unit) {
        if (visible || !savesInBackground || !folders.any()) return done(false)
        worker.execute {
            var waits = false
            if (!visible) {
                inBackground = true
                backgroundRuns++
                Process.setThreadPriority(Process.THREAD_PRIORITY_BACKGROUND)
                runCatching {
                    val core = core()
                    if (!core.account().linked) return@runCatching
                    val r = folders.background(core)
                    waits = r.offline || r.problem != null || r.linked.any(::unsent)
                    if (r.problem == null && !visible) later.tell(r.linked.flatMap { it.games }.filter { it.state == "conflict" || it.state == "failed" }.map { it.name })
                }.onFailure { waits = true }
                Process.setThreadPriority(Process.THREAD_PRIORITY_DEFAULT)
                inBackground = false
            }
            main.post { done(waits) }
        }
    }

    /** Android takes its time back: what is being written ends. */
    fun stopBackground() {
        if (inBackground) core?.interrupt()
    }

    // The updates of SyncSave itself (story 10.7).

    /** This build updates itself, and does it alone. */
    val updatesItself: Boolean get() = updates.possible
    val updatesAlone: Boolean get() = updates.automatic

    fun updateAlone(on: Boolean) {
        updates.automatic = on
        later.arrangeUpdates(on && model.linked)
        if (on) lookForUpdate(true) else show(model.copy(update = ""))
    }

    /** The Core, from the thread of the updates. */
    private fun coreNow(): App = core ?: worker.submit<App> { core() }.get()

    /** Once a day, asks the Service whether there is a newer version. A
     *  failure is not told: the next opening asks again. */
    private fun lookForUpdate(now: Boolean = false) {
        if (!updates.possible || !updates.automatic || !visible || !model.linked) return
        later.arrangeUpdates(true)
        if (looking || !now && !updates.due()) return
        looking = true
        updater.execute {
            val found = runCatching { coreNow().checkUpdate() }.getOrNull()
            main.post {
                looking = false
                if (found != null && found.problem.isEmpty()) known(found.version)
            }
        }
    }

    private fun known(version: String) {
        updates.asked()
        updates.found = version
        show(model.copy(update = if (updates.automatic) version else ""))
    }

    /** "Update": one press downloads, then installs. Android first wants to
     *  hear once that SyncSave may install. */
    fun update() {
        if (model.busy) return
        show(model.copy(screen = Screen.UPDATE, updating = UpdateStep.ALLOW, updateProblem = null, problem = null, notice = null))
        if (updates.allowed()) download()
    }

    fun updatePermission(): Intent = updates.permission().also { updates.waits = true }

    /** The page of Android that gives the permission does not open. */
    fun updateStuck() = show(model.copy(updating = UpdateStep.FAILED, updateProblem = Mobile.ProblemUpdateKey))

    /** The progress of the download, -1 when unknown. */
    fun updatePercent(): Long = core?.updatePercent() ?: -1

    private fun download() {
        val mine = ++updateTurn
        updates.waits = false
        show(model.copy(updating = UpdateStep.DOWNLOAD))
        // SyncSave on the screen: no game is played.
        val install = updates.Install(
            may = {
                (mine == updateTurn && visible).also { if (it) main.post { if (mine == updateTurn) show(model.copy(updating = UpdateStep.INSTALL)) } }
            },
            ask = { question ->
                main.post {
                    show(model.copy(updateAsks = true))
                    runCatching { context.startActivity(question.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
                }
            },
            since = { if (top) SystemClock.elapsedRealtime() - topSince else 0 },
        )
        updater.execute {
            val done = if (mine == updateTurn) runCatching { coreNow().applyUpdate(install) }.getOrNull() else null
            main.post { if (mine == updateTurn) updated(done) }
        }
    }

    private fun updated(done: Update?) {
        updateTurn++
        val problem = if (done == null) Mobile.ProblemUpdate else done.problem
        when {
            problem.isNotEmpty() -> show(model.copy(updating = UpdateStep.FAILED, updateProblem = problem))
            else -> {
                // Put off, the line stays; else there was nothing newer.
                if (done?.later != true) known("")
                leaveUpdate()
            }
        }
    }

    private fun leaveUpdate() {
        if (model.screen == Screen.UPDATE) show(model.copy(screen = Screen.HOME, updateProblem = null))
        next()
    }

    /** Gives up a download; what Android works on goes on. */
    private fun cancelUpdate() {
        updateTurn++
        core?.interruptUpdate()
    }

    /** Asked by Android, which found the console idle: finds a newer version,
     *  and installs it where no question is needed. */
    fun backgroundUpdate(done: () -> Unit) {
        // Nor beside the update the player started, which Android may still ask about.
        if (!updates.possible || !updates.automatic || visible || model.screen == Screen.UPDATE) return done()
        val mine = ++updateTurn
        alone = mine
        val may = { mine == updateTurn && !visible && updates.nobodyPlays() }
        updater.execute {
            runCatching {
                val found = coreNow().checkUpdate()
                if (found.problem.isNotEmpty()) return@runCatching
                main.post { known(found.version) }
                if (found.version.isEmpty() || !updates.alone || !updates.allowed() || !may()) return@runCatching
                coreNow().applyUpdate(updates.Install(may))
            }
            main.post(done)
        }
    }

    fun stopBackgroundUpdate() {
        if (alone == updateTurn) cancelUpdate()
    }

    /** What only waits for the network or a quiet moment, not for a licence. */
    private fun unsent(l: Linked) = l.games.any { it.state in UNSENT && it.why != "android.why.licence" }

    /** What waited for the call that just ended. */
    private fun next() {
        if (model.busy || model.scanning) return
        if (due && model.screen == Screen.HOME && top) sync()
        else if (stale) scan()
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
            aboutCovers { c -> c.showCovers(model.look == Look.COVERS, Texts(context).language) }
            Triple(it.account(), folders.emulators(it), it.profiles()) to imagesOf(it.images())
        }) { (known, images) ->
            val (it, emulators, people) = known
            show(model.copy(emulators = emulators, folders = folders.last(emulators), images = images).with(people))
            plan(it.linked)
            val installed = visible && updates.justDone()
            if (installed) Toast.makeText(context, Texts(context)["android.update.done"], Toast.LENGTH_LONG).show()
            if (it.problem.isNotEmpty()) {
                show(model.copy(busy = false, problem = it.problem))
            } else if (it.linked) {
                home(it)
                lookForUpdate()
                val chosen = picked
                picked = null
                if (installed || chosen != null || updates.waits) asks = false
                if (chosen != null) {
                    show(model.copy(screen = Screen.FOLDER, app = chosen.first, role = chosen.second))
                    chosen(chosen.third)
                } else {
                    // Once on top: the proofs that an emulator is closed are
                    // read first.
                    due = folders.any()
                    if (!due) refresh()
                    // Back from the page of Android that gives the permission.
                    if (visible && updates.waits && updates.allowed()) update()
                    whoPlays()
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

    private fun Model.with(p: Profiles?): Model =
        if (p == null || p.problem.isNotEmpty()) this else copy(players = players(p.list), player = p.current)

    /** "Who plays?", when SyncSave opens: never before a choice that waits, nor
     *  while it is being set up, nor when the player comes back from a game. */
    private fun whoPlays() {
        if (!asks || !model.linked || model.busy) return
        asks = false
        val waits = model.folders.any { l -> l.profiles.isNotEmpty() || l.games.any { it.state == "conflict" } }
        if (model.screen !in PATH || playing != null || waits || !folders.any() || model.players.isEmpty()) return
        show(model.copy(screen = Screen.PLAYERS, named = "", renaming = false, problem = null, notice = null))
    }

    private fun home(a: Account, notice: String? = null) =
        show(blank(Screen.HOME).copy(notice = notice, capitals = model.capitals).with(a))

    /** A screen that keeps what is known of the folders and of the updates only. */
    private fun blank(screen: Screen) =
        Model(
            screen, emulators = model.emulators, folders = model.folders, update = model.update, players = model.players, player = model.player,
            look = model.look, images = model.images, covers = model.covers,
        )

    /** The activity shows: what waited goes on. opened tells that the player
     *  opens SyncSave, rather than Android showing its screen again. */
    fun started(wasPairing: Boolean, opened: Boolean) {
        visible = true
        // Asked once it is known who may play; not after a later return.
        asks = opened || asks && model.screen == Screen.LOADING
        if (opened) headKnown = false
        later.opened()
        connection.watch()
        lookForUpdate()
        when (model.screen) {
            Screen.LOADING -> pairAtStart = wasPairing
            Screen.PAIR -> if (!model.busy) pollPairing()
            Screen.HOME -> if (!model.busy && !folders.any()) refresh()
            else -> {}
        }
        whoPlays()
    }

    fun stopped() {
        visible = false
        val left = due || stale || model.scanning || model.screen == Screen.GATE && model.busy || model.folders.any(::unsent)
        if (left && savesInBackground && model.linked && folders.any()) later.soon()
        connection.rest()
        // The player leaves, perhaps for a game: nothing is downloaded meanwhile.
        if (model.screen == Screen.UPDATE && model.updating == UpdateStep.DOWNLOAD) {
            cancelUpdate()
            leaveUpdate()
        }
        main.removeCallbacks(poll)
        main.removeCallbacks(again)
    }

    /** What failed goes on without the player: the pairing always, the home
     *  screen when the network is what lacks. */
    fun goesOn(m: Model) = m.problem == Mobile.ProblemOffline && (m.screen == Screen.PAIR || m.screen == Screen.HOME && !connection.there)

    /** The network is back: goes on with what waited for it. */
    private fun reconnect() {
        lookForUpdate()
        if (!visible || model.busy || model.scanning) return
        val offline = model.problem == Mobile.ProblemOffline
        when {
            model.screen == Screen.PAIR && (offline || model.problem == Mobile.ProblemGeneric) -> {
                failures = 0
                pollPairing()
            }
            model.screen != Screen.HOME || !offline -> {}
            !folders.any() -> refresh()
            top -> sync()
            else -> due = true
        }
    }

    /** The activity is the one the player acts on, or not any more. */
    fun top(isTop: Boolean) {
        if (isTop && !top) topSince = SystemClock.elapsedRealtime()
        top = isTop
        // Elsewhere, a game may be played: no picture is read meanwhile.
        core?.shown(isTop)
        if (isTop) calmSoon()
        closure.top(isTop)
        if (!isTop) return
        val gate = model.gate
        val failed = opened?.takeIf { (gate, at) -> SystemClock.elapsedRealtime() - at < if (silent(gate.app)) OPENS else STOPS }?.first
        opened = null
        if (failed != null && model.screen == Screen.HOME && !model.busy) {
            due = true
            return show(model.copy(screen = Screen.GATE, gate = failed.copy(step = Step.LIST, doubt = silent(failed.app) && !stopped(failed.app), returned = true), problem = null, notice = null))
        }
        when {
            model.screen == Screen.GATE && gate?.doubt == true -> if (stopped(gate.app)) show(model.copy(gate = gate.copy(doubt = false)))
            // Back from the page of Android that closes the emulator: it goes
            // on without another question (E10-REQ-38).
            model.screen == Screen.GATE && gate?.step == Step.CLOSE && !model.busy -> fetch(gate)
            // Back from the page of Android that gives the permission.
            model.screen == Screen.UPDATE && model.updating == UpdateStep.ALLOW && updates.allowed() -> download()
            model.linked && folders.any() -> {
                due = true // a game may have been played meanwhile
                if (playing != null && model.scanning && model.screen == Screen.HOME) sync() else next()
            }
        }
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
                due = folders.any()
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
        call({ it.refresh() to it.profiles() }) { (it, people) ->
            when {
                it.removed || !it.linked -> show(blank(Screen.WELCOME).copy(notice = "android.removed"))
                it.problem.isNotEmpty() -> show(model.with(it).copy(busy = false, problem = it.problem))
                else -> show(
                    model.with(it).with(people).copy(busy = false, problem = null, notice = if (asked) "android.home.checked" else model.notice),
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
                prefs.edit().remove("name").remove("last_game").apply()
                folders.forgetLast()
                later.arrange(false)
                later.arrangeUpdates(false)
                show(blank(Screen.WELCOME).copy(notice = "android.unpaired", players = emptyList(), player = ""))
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
        failures = 0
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
                due = folders.any()
                refresh()
            }
            p.problem.isNotEmpty() -> {
                // The code still holds until it expires; the wait goes on.
                val valid = known && SystemClock.elapsedRealtime() < codeDeadline
                show(model.copy(busy = false, problem = p.problem, code = model.code.takeIf { valid }))
                // Any other refusal waits for the player.
                if (visible && p.problem == Mobile.ProblemOffline) main.postDelayed(poll, pause())
            }
            p.code.isEmpty() -> {
                // The Core has no pairing in progress. After a failure, the
                // screen stays as it is while a code is asked again.
                if (model.problem != null && !model.busy) return call({ it.join() }, ::paired)
                show(model.copy(busy = false))
                join()
            }
            else -> {
                codeDeadline = SystemClock.elapsedRealtime() + p.expiresInMS
                retry = ::pollPairing
                failures = 0
                show(model.copy(busy = false, problem = null, code = p.code))
                if (visible) main.postDelayed(poll, POLL_EVERY)
            }
        }
    }

    /** How long to wait after a failure: less and less often, and hardly ever
     *  without a network, whose return is told. */
    private fun pause(): Long {
        failures++
        if (!connection.there) return POLL_AT_MOST
        return minOf(POLL_AT_MOST, POLL_AFTER_FAILURE shl minOf(3, maxOf(0, failures - 2)))
    }

    /** The answer of the call left behind may have linked or unlinked this
     *  device: the Core says. */
    private fun settle(work: (App) -> Unit = {}) = call({ work(it); it.account() }) {
        if (it.linked && !model.linked) home(it, "console.linked")
        if (!it.linked && model.linked) show(blank(Screen.WELCOME))
    }

    // The folders of the games (story 10.4).

    /** Reads the folders linked, while the screens stay usable. */
    fun scan() {
        if (!folders.any()) {
            stale = false
            return
        }
        stale = true
        retry = { scan() }
        call({ core -> folders.scan(core) }) { r ->
            stale = false
            read(r)
        }
        show(model.copy(scanning = true, notice = null))
    }

    private fun read(r: Reading) {
        if (r.problem != null) return show(model.copy(scanning = false, emulators = r.emulators, problem = r.problem).with(r.people))
        // The game on the screen stays there, with what is known of it now.
        val again = model.game?.let { g -> r.linked.find { it.id == model.app }?.games?.find { it.system == g.system && it.ref == g.ref } }
        val screen = if (model.screen in GAME_SCREENS && again == null) Screen.GAMES else model.screen
        picturesDue = true
        coversDue = true
        show(model.copy(screen = screen, scanning = false, emulators = r.emulators, folders = r.linked, game = again).with(r.people))
    }

    // The synchronisation (story 10.2).

    /** Synchronises while the screens stay usable: when the application opens,
     *  and when the player comes back from a game (E10-REQ-42). */
    private fun sync() {
        due = true
        val played = playing
        retry = ::syncNow
        call({ core -> folders.sync(core) { if (played != null) it.afterPlay(played) else it.sync(false) } }) { r ->
            due = false
            stale = false
            if (r.problem == null) playing = null
            read(r)
            arrived(r.linked)
            if (r.offline) show(model.copy(problem = "android.error.offline")) else if (r.problem == null) refresh()
        }
        show(model.copy(scanning = true, problem = null, notice = null))
    }

    /** "Sync now" (E10-REQ-43). */
    fun syncNow() {
        if (!model.busy) fetch(Gate("", play = false))
    }

    /** "Play" (E10-REQ-35): the last save arrives, then the emulator opens. */
    fun play(id: String) {
        if (!model.busy) fetch(Gate(id, play = true))
    }

    /** "Play" on a save: it takes its place, then the emulator opens on it. */
    fun play(p: Playthrough, name: String) {
        val g = model.game ?: return
        if (!model.busy) fetch(Gate(model.app, play = true, chosen = Chosen(g.adapter, g.title, p.id, name, g.name, told = !opensGame(model.app, g))))
    }

    /** "Play" opens this game, not the list of its emulator. */
    fun opensGame(app: String, g: Game) =
        g.opens && "$app/${g.adapter}" !in onList && model.emulators.find { it.id == app }?.let(opener::can) == true

    /** The games that the player had to choose on the list of their emulator,
     *  by Adapter: a core of RetroArch that is not there any more opens none. */
    private var onList: Set<String>
        get() = prefs.getStringSet("on_list", null).orEmpty().toSet()
        set(value) = prefs.edit().putStringSet("on_list", value).apply()

    private fun silent(app: String) = model.emulators.find { it.id == app }?.let(opener::saysNothing) == true

    /** The player opened SyncSave: the emulator did not stop under it. */
    fun openedByPlayer() {
        if (opened?.first?.let { silent(it.app) } == false) opened = null
    }

    private fun stopped(app: String) = model.emulators.find { it.id == app }?.installed?.let { Closure.isStopped(context, it) } == true

    private fun fetch(gate: Gate) {
        retry = { fetch(gate) }
        show(model.copy(screen = Screen.GATE, gate = gate.copy(step = Step.FETCH), busy = true, problem = null, notice = null))
        val c = gate.chosen
        ready?.file?.close()
        ready = null
        call({ core ->
            val r = folders.sync(core) {
                if (c != null) it.playWith(gate.app, c.adapter, c.title, c.id) else if (gate.play) it.play(gate.app) else it.sync(true)
            }
            r to c?.let { folders.ready(core, gate.app, it.adapter, it.title) }
        }) { (r, file) ->
            ready = file
            read(r)
            if (r.problem != null) return@call show(atHome().copy(problem = r.problem))
            stale = false
            due = false
            fetched(gate, r)
        }
    }

    private fun atHome() = model.copy(screen = Screen.HOME, gate = null, busy = false, problem = null, notice = null)

    private fun fetched(gate: Gate, r: Reading) {
        val concerned = r.linked.filter { !gate.play || it.id == gate.app }
        // One that Android does not show cannot be closed from here.
        val waiting = concerned.firstOrNull { l -> l.games.any { it.pending } && r.emulators.any { it.id == l.id && it.installed != null } }
        val games = concerned.flatMap { it.games }
        val conflicts = games.filter { it.state == "conflict" }
        val unwritten = games.filter { it.why.startsWith("android.why.write") }
        val step = { g: Gate -> show(model.copy(busy = false, gate = g)) }
        val chosen = gate.chosen
        if (chosen != null && r.refused.isNotEmpty()) {
            // The emulator stays closed: its folder does not hold the save chosen.
            val game = concerned.flatMap { it.games }.find { it.adapter == chosen.adapter && it.title == chosen.title }
            val at = gate.copy(
                games = chosen.game, refused = r.refused, why = game?.why.orEmpty(),
                held = game?.playthroughs?.find { it.id == game.holds },
            )
            val e = r.emulators.find { it.id == gate.app }
            return when {
                r.refused == Mobile.RefusedOpen && e?.installed != null -> step(closing(at, e, gate.asked))
                r.refused == Mobile.RefusedConflict && game != null -> step(at.copy(step = Step.CONFLICT, conflict = gate.app to game))
                else -> step(at.copy(step = Step.HELD))
            }
        }
        when {
            waiting != null -> {
                val e = r.emulators.first { it.id == waiting.id }
                step(closing(gate.copy(app = e.id, games = names(waiting.games.filter { it.pending })), e, gate.asked && gate.app == e.id))
            }
            unwritten.isNotEmpty() -> step(gate.copy(step = Step.FAILED, games = names(unwritten), why = unwritten[0].why))
            gate.play && conflicts.isNotEmpty() -> step(gate.copy(
                step = Step.CONFLICT, games = names(conflicts),
                conflict = concerned.first { l -> conflicts.any { it in l.games } }.let { l -> l.id to l.games.first { it.state == "conflict" } },
            ))
            gate.play -> {
                if (chosen != null) lastGame = key(gate.app, chosen.adapter, chosen.title)
                launch(gate, names(games.filter { it.arrived }), r.offline)
            }
            else -> {
                show(atHome().copy(problem = if (r.offline) "android.error.offline" else null))
                arrived(r.linked)
                retry = ::syncNow
            }
        }
    }

    private fun closing(gate: Gate, e: Emulator, asked: Boolean) = gate.copy(
        step = Step.CLOSE, asked = asked,
        offer = prefs.getBoolean("closed_once", false) && e.leftScreens.isNotEmpty() && !closure.allowed(),
    )

    private fun names(games: List<Game>) = games.joinToString(", ") { it.name }

    /** Says which saves this synchronisation brought. */
    private fun arrived(linked: List<Linked>) {
        val games = names(linked.flatMap { it.games }.filter { it.arrived })
        if (games.isNotEmpty() && model.screen == Screen.HOME) show(model.copy(notice = "android.home.received", received = games))
    }

    /** Opens the emulator of the gate with what this console holds. */
    fun playAnyway() {
        val gate = model.gate ?: return
        if (!model.busy) launch(gate, "", false)
    }

    /** Opens the emulator on its list, and the player chooses the game there. */
    fun openList() {
        val gate = model.gate ?: return
        if (!model.busy) launch(gate.copy(chosen = gate.chosen?.copy(told = true)), "", false, list = true)
    }

    /** Opens the game chosen, else the emulator on its list: never on the list
     *  when the page of the game did not say so. */
    private fun launch(gate: Gate, arrived: String, offline: Boolean, list: Boolean = false) {
        val id = gate.app
        show(atHome())
        // The player went elsewhere meanwhile: nothing opens over it.
        if (!top) return
        val e = model.emulators.find { it.id == id }
        val intent = e?.let(folders::launcher)
        playing = id
        val file = ready.takeIf { gate.chosen != null && !list && "$id/${gate.chosen.adapter}" !in onList }
        // Android 11 starts an emulator again when it is closed by hand over a
        // list that never showed: the list is then only for the usage access,
        // which needs it to see that a game was left.
        val under = Build.VERSION.SDK_INT >= 31 || closure.allowed()
        val game = if (e != null && intent != null && file != null) runCatching { opener.intents(e, intent, file, under) }.getOrNull() else null
        val open = game != null && runCatching { context.startActivities(game) }.isSuccess
        opened = if (open) gate to SystemClock.elapsedRealtime() else null
        if (!open && intent != null && gate.chosen?.told == false) {
            playing = null
            return show(model.copy(screen = Screen.GATE, gate = gate.copy(step = Step.LIST)))
        }
        if (!open && (intent == null || runCatching { context.startActivity(intent) }.isFailure)) {
            playing = null
            return show(model.copy(problem = "android.gate.no_launch"))
        }
        folders.opened(id)
        if (savesInBackground) later.afterPlay()
        val texts = Texts(context)
        val said = if (offline) texts["gate.offline"] else if (arrived.isNotEmpty()) texts["android.home.received", "games" to arrived] else return
        Toast.makeText(context, said, Toast.LENGTH_LONG).show()
    }

    /** The page of Android where the player closes the emulator. */
    fun closing(): Intent {
        val gate = requireNotNull(model.gate)
        prefs.edit().putBoolean("closed_once", true).apply()
        show(model.copy(gate = gate.copy(asked = true)))
        if (gate.doubt) gate.chosen?.let { onList += "${gate.app}/${it.adapter}" }
        val e = model.emulators.first { it.id == gate.app }
        val name = closure.open(e) ?: e.installed
        return Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$name"))
    }

    /** The page of Android that gives the usage access. */
    fun usage() = Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)

    /** The games read so far by the scan in progress. */
    fun readGames(): Long = core?.readGames() ?: 0

    fun stopScan() {
        if (!model.scanning) return
        turn++
        stale = false
        due = false
        core?.interrupt()
        show(model.copy(scanning = false, notice = Mobile.ProblemStopped))
    }

    /** The emulators installed now; the only one that is not linked yet comes
     *  without a question. */
    fun emulators() {
        if (model.busy) return
        show(model.copy(screen = Screen.EMULATORS, busy = true, problem = null, notice = null))
        call({ folders.emulators(it) }) { found ->
            val only = found.filter { it.installed != null && !folders.linked(it.id) }.singleOrNull()
            val at = model.copy(busy = false, emulators = found, others = found.none { it.installed != null }, only = only != null)
            show(if (only == null) at else at.copy(screen = Screen.FOLDER, app = only.id, role = Mobile.RoleSaves))
        }
    }

    /** Shows a state of the folders, for the pictures of the tests. */
    internal fun preview(l: Linked) = show(model.copy(folders = listOf(l)))
    internal fun preview(step: UpdateStep, problem: String? = null) = show(model.copy(screen = Screen.UPDATE, updating = step, updateProblem = problem))
    internal fun preview(screen: Screen, gate: Gate? = null) = show(model.copy(screen = screen, gate = gate, busy = gate?.step == Step.FETCH, scanning = false, problem = null))

    internal fun preview(change: (Model) -> Model) = show(change(model))

    /** Every emulator of the catalogue. */
    fun others() = show(model.copy(screen = Screen.EMULATORS, others = true, only = false, problem = null, notice = null))

    /** An emulator: its games once linked, else its folder to choose. */
    fun emulator(id: String) {
        val linked = model.folders.any { it.id == id }
        show(model.copy(screen = if (linked) Screen.GAMES else Screen.FOLDER, app = id, role = Mobile.RoleSaves, only = false, problem = null, notice = null))
    }

    fun folder(role: String) = show(model.copy(screen = Screen.FOLDER, role = role, problem = null, notice = null))

    /** The folder the picker opens on, when it is the one to choose. */
    fun foundFolder(): String? = model.emulator?.let { folders.found(it, model.role) }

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
                later.arrange(savesInBackground)
                stale = true
                due = true // once the player is done
                show(model.copy(screen = Screen.GAMES, busy = false, only = false, folders = linked.sortedBy { l -> model.emulators.indexOfFirst { it.id == l.id } }))
            }
        }
    }

    /** A game of an emulator: on the shelf when it is followed, else what is to
     *  be said of it. */
    fun game(app: String, g: Game) = if (g.status == "known") {
        show(onShelf(app, g).copy(screen = Screen.HOME, problem = null, notice = null))
        next()
    } else show(model.copy(screen = Screen.GAME, app = app, game = g, renaming = false, problem = null, notice = null))

    // The shelf.

    private fun onShelf(app: String, g: Game?, missing: Boolean = false) =
        model.copy(app = app, game = g, missing = missing, taken = null, renaming = false, removing = false)

    /** The player took a game in hand, or the outline of the one that is
     *  missing: nothing changes before "Play". */
    fun choose(app: String, g: Game) {
        headKnown = head != null
        show(onShelf(app, g))
    }

    fun chooseMissing() = show(onShelf(model.app, null, missing = true))
    fun unchoose() = show(onShelf(model.app, null))

    /** What follows is about this game, which the shelf shows. */
    fun hold(app: String, g: Game) {
        if (model.app != app || model.game != g) show(onShelf(app, g).copy(renaming = model.renaming, removing = model.removing))
    }

    /** The save that "Play" puts in place. */
    fun take(p: Playthrough) = show(model.copy(taken = p.id, removing = false))

    /** The game played last, which comes first with its console. */
    fun firstOnShelf(games: List<ShelfGame>): ShelfGame? {
        if (headKnown) return head
        head = lastOne(games) ?: games.find { key(it.app, it.game.adapter, it.game.title) == lastGame }
        headKnown = head != null && !model.scanning && model.folders.all { it.read }
        return head
    }

    /** Cartridges, or covers: the shelf changes at once. */
    fun look(look: Look) {
        if (look == model.look) return
        prefs.edit().putString("look", look.name).apply()
        coversDue = true
        show(model.copy(look = look, removing = false))
        aboutCovers { it.showCovers(look == Look.COVERS, Texts(context).language) }
    }

    /** The answer of the player: may the covers that are missing be downloaded? */
    fun allowCovers(yes: Boolean) {
        coversDue = yes
        // The question goes at once; the Core tells what it kept.
        show(model.copy(covers = model.covers?.copy(allowed = yes, answered = true)))
        aboutCovers { it.allowCovers(yes, Texts(context).language) }
    }

    fun coversAnywhere(on: Boolean) {
        prefs.edit().putBoolean("covers_anywhere", on).apply()
        coversDue = true
        show(model)
        calmSoon()
    }

    fun removing() = show(model.copy(removing = true))

    fun removeCover(g: Game) {
        show(model.copy(removing = false))
        aboutCovers {
            val problem = it.removeCover(g.adapter, g.title)
            if (problem.isNotEmpty()) main.post { show(model.copy(problem = problem)) }
            it.covers()
        }
    }

    private fun aboutCovers(ask: (App) -> app.syncsave.core.mobile.Covers) = aside.execute {
        val core = runCatching { coreNow() }.getOrNull() ?: return@execute
        val c = runCatching { ask(core) }.recoverCatching { core.covers() }.getOrNull() ?: return@execute
        val images = imagesOf(core.images())
        main.post { show(model.copy(covers = Covers(c.available, c.allowed, c.answered, c.source, c.url), images = if (drawn == null) images else model.images)) }
    }

    /** The pictures of the shelf, which outlive the screen: Android may rebuild
     *  it during a game, and the shelf then comes back whole. */
    val pictures = Pictures(::picture)

    /** A picture of the shelf, as the Core keeps it; not on the main thread. */
    private fun picture(id: String): ByteArray? = (drawn ?: { core?.image(it) })(id)

    /** Invented pictures, for the tests. */
    @Volatile internal var drawn: ((String) -> ByteArray?)? = null

    private fun calmSoon() {
        main.removeCallbacks(calm)
        if (top && model.screen == Screen.HOME && !model.busy && !model.scanning && (picturesDue || coversDue)) main.postDelayed(calm, CALM)
    }

    /** Looks for the pictures of the games, a little at a time, then for the
     *  covers the player agreed to: only while the shelf shows and nothing else
     *  goes on, and any call gives it up. */
    private fun picturesNow() {
        if (!top || model.screen != Screen.HOME || model.busy || model.scanning) return
        val covers = fetches(model)
        val now = SystemClock.elapsedRealtime()
        if (!picturesDue && (!covers || now < coverAt)) {
            if (covers) main.postDelayed(calm, coverAt - now)
            return
        }
        val mine = turn
        val pictures = picturesDue
        worker.execute {
            val core = core ?: return@execute
            // A call that comes from now on ends this turn in the Core too.
            val at = core.turn()
            if (mine != turn) return@execute
            val more = runCatching { if (pictures) core.readPictures(at) else core.fetchCover(at) }.getOrDefault(false)
            folders.rest()
            val images = imagesOf(core.images())
            main.post {
                if (mine != turn) return@post
                if (pictures) picturesDue = more else {
                    coversDue = more
                    coverAt = SystemClock.elapsedRealtime() + COVER_EVERY
                }
                show(model.copy(images = images))
                calmSoon()
            }
        }
    }

    /** Runs a choice of the player, then reads the folders again. */
    private fun choice(work: (App) -> String) {
        if (model.busy) return
        retry = { choice(work) }
        show(model.copy(busy = true, problem = null, notice = null))
        call(work) { problem ->
            stale = problem.isEmpty()
            due = due || stale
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

    // Two progresses of a game, its playthroughs, and who plays (AD-25).

    /** Shows the versions of a game in conflict; then is what goes on once the
     *  player has chosen. */
    fun decide(emulator: String, g: Game, then: Gate = Gate("", play = false)) {
        if (model.busy) return
        retry = { decide(emulator, g, then) }
        show(model.copy(screen = Screen.CONFLICT, app = emulator, game = g, then = then, sides = emptyList(), both = false, busy = true, problem = null, notice = null))
        call({ it.sides(g.key) }) {
            show(model.copy(busy = false, sides = sides(it.list), problem = it.problem.ifEmpty { null }))
        }
    }

    fun both() = show(model.copy(both = !model.both))

    fun take(side: Side) {
        val then = model.then ?: return
        val both = model.both
        change({ it.decide(side.version, both) }) { fetch(then) }
    }

    /** Runs a change of the playthroughs, or a choice between two versions,
     *  then shows the games again. */
    private fun change(work: (App) -> Synced, done: (Reading) -> Unit) {
        if (model.busy) return
        retry = { change(work, done) }
        show(model.copy(busy = true, problem = null, notice = null))
        call({ core -> folders.sync(core, work) }) { r ->
            show(model.copy(busy = false, problem = r.problem))
            if (r.problem != null) return@call
            stale = false
            read(r)
            done(r)
        }
    }

    // A new save, its name first.

    fun newSave() = show(model.copy(
        screen = Screen.RENAME, naming = Naming.NEW_SAVE, named = "", draft = "", capitals = true, problem = null, notice = null,
    ))

    /** Creates the save named, from nothing or from a copy of the current one. */
    fun begin(copied: Boolean) {
        val g = model.game ?: return
        val name = model.draft.trim()
        change({ it.startPlaythrough(g.adapter, g.title, name, copied) }) {
            if (model.screen == Screen.NEW_SAVE) show(model.copy(screen = Screen.HOME, draft = "", taken = null))
        }
    }

    /** The buttons of the screen then name what they are on, or play again. */
    fun renaming(on: Boolean) = show(model.copy(renaming = on, problem = null, notice = null))

    fun name(p: Playthrough) = name(Naming.SAVE, p.id, p.name)
    fun name(p: Player) = name(Naming.PLAYER, p.id, p.name)
    fun newPlayer() = name(Naming.PLAYER, "", "")

    private fun name(what: Naming, id: String, now: String) = show(model.copy(
        screen = Screen.RENAME, naming = what, named = id, draft = now, capitals = now.isEmpty(), renaming = false, problem = null, notice = null,
    ))

    /** Who plays: the players are those of the last synchronisation. */
    fun players() {
        if (!model.busy) show(model.copy(screen = Screen.PLAYERS, named = "", renaming = false, problem = null, notice = null))
    }

    /** The games of a player. The one who plays already finds them at once, with
     *  or without a connection. */
    fun play(p: Player) {
        if (model.busy) return
        if (p.id == model.player) {
            show(atHome())
            return next()
        }
        change({ it.useProfile(p.id) }) { r ->
            lastGame = null
            headKnown = false
            show(atHome().copy(game = null, missing = false, taken = null, problem = if (r.offline) Mobile.ProblemOffline else null))
            if (r.offline) retry = ::syncNow
        }
    }

    // The settings.

    fun open(screen: Screen) {
        if (model.busy) return
        val name = if (screen == Screen.RENAME) model.name else ""
        show(model.copy(screen = screen, problem = null, notice = null, link = null, draft = name, naming = Naming.DEVICE))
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
            // The first letter of a name is a capital, the others are not.
            val capitals = model.capitals && (model.draft.isNotEmpty() || model.naming == Naming.DEVICE || text.isBlank())
            show(model.copy(draft = model.draft + text, capitals = capitals, problem = null, notice = null))
        }
    }

    fun erase() {
        val d = model.draft
        if (!model.busy && d.isNotEmpty()) show(model.copy(draft = d.substring(0, d.offsetByCodePoints(d.length, -1)), problem = null))
    }

    fun capitals() = show(model.copy(capitals = !model.capitals))

    /** The name typed is the right one. */
    fun rename() {
        if (model.busy) return
        val name = model.draft.trim()
        if (name.isEmpty()) return show(model.copy(problem = null, notice = "android.name.first"))
        // Nothing is created yet: how it begins is asked next.
        if (model.naming == Naming.NEW_SAVE) return show(model.copy(screen = Screen.NEW_SAVE, problem = null, notice = null))
        retry = ::rename
        val named = model.named
        if (model.naming == Naming.SAVE) {
            val g = model.game ?: return
            return change({ it.renamePlaythrough(g.adapter, g.title, named, name) }) { show(model.copy(screen = Screen.HOME)) }
        }
        show(model.copy(busy = true, problem = null, notice = null))
        if (model.naming == Naming.PLAYER) return call({ it.nameProfile(named, name) }) {
            if (it.problem.isNotEmpty()) return@call show(model.copy(busy = false, problem = it.problem))
            val before = model.players
            // The new one joins the fire, and plays once chosen: a whole family
            // comes without moving the saves each time.
            val now = model.copy(screen = Screen.PLAYERS, busy = false, draft = "").with(it)
            show(now.copy(named = named.ifEmpty { now.players.find { p -> before.none { it.id == p.id } }?.id.orEmpty() }))
        }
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
            Screen.LOADING, Screen.WELCOME -> return false
            Screen.HOME -> if (left.renaming) renaming(false) else if (left.first) return false else if (left.busy) return true else players()
            Screen.PLAYERS -> when {
                left.renaming -> renaming(false)
                left.busy -> {
                    show(left.copy(busy = false, problem = null, notice = null))
                    stale = folders.any()
                    due = due || stale
                    settle()
                }
                left.first -> return false
                else -> show(atHome())
            }
            Screen.PAIR -> {
                show(blank(Screen.WELCOME))
                settle { it.cancelJoin() }
            }
            // Android has it: it ends by itself, or asks.
            Screen.UPDATE -> if (left.updating != UpdateStep.INSTALL) {
                if (left.updating == UpdateStep.DOWNLOAD) cancelUpdate()
                updates.waits = false
                leaveUpdate()
            }
            Screen.SETTINGS, Screen.EMULATORS, Screen.GAMES, Screen.GATE -> {
                show(left.copy(screen = Screen.HOME, busy = false, problem = null, notice = null, gate = null))
                if (left.screen == Screen.GATE && left.busy) due = true
                // What goes on is given up: the synchronisation starts again.
                if (due && top && (left.busy || !left.scanning || stale)) sync()
            }
            Screen.FOLDER, Screen.GAME -> {
                val to = if (left.linkedApp != null) Screen.GAMES else if (left.only) Screen.HOME else Screen.EMULATORS
                show(left.copy(screen = to, busy = false, problem = null, notice = null, game = null))
                if (left.busy) {
                    stale = folders.any()
                    settle()
                } else if (to == Screen.HOME) next()
            }
            // Its name, to change it: nothing is created.
            Screen.NEW_SAVE -> {
                show(left.copy(screen = Screen.RENAME, busy = false, problem = null, notice = null))
                if (left.busy) {
                    stale = folders.any()
                    settle()
                }
            }
            Screen.CONFLICT -> {
                // A choice left aside opens nothing: both versions stay.
                show(left.copy(screen = Screen.HOME, busy = false, problem = null, notice = null, then = null, gate = null))
                if (left.busy) {
                    stale = folders.any()
                    settle()
                }
            }
            Screen.RENAME -> {
                val to = when (left.naming) {
                    Naming.DEVICE -> Screen.SETTINGS
                    Naming.PLAYER -> Screen.PLAYERS
                    Naming.SAVE, Naming.NEW_SAVE -> Screen.HOME
                }
                show(left.copy(screen = to, busy = false, problem = null, notice = null))
                if (left.busy) settle()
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
        const val POLL_AT_MOST = 30_000L

        /** A network just back is not ready at once, and tells it twice. */
        const val SETTLE = 500L
        const val MAX_NAME = 64

        /** Back from a game before that, it may not have opened. */
        const val OPENS = 60_000L

        /** Uncovered by its emulator before that, the same. */
        const val STOPS = 15_000L

        /** The shelf shows, and the ring goes along it, before any picture is
         *  looked for; a cover is asked for no more often than on a PC. */
        const val CALM = 300L
        const val COVER_EVERY = 5_000L

        val UNSENT = setOf("local_changes", "upload_pending")

        /** The screens of one game. */
        val GAME_SCREENS = setOf(Screen.GAME, Screen.NEW_SAVE)

        /** The screens that who plays may come before, when SyncSave opens. */
        val PATH = setOf(Screen.HOME, Screen.GAMES, Screen.GAME, Screen.SETTINGS, Screen.EMULATORS)

        fun key(app: String, adapter: String, title: String) = "$app/$adapter/$title"
    }
}
