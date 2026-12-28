package app.syncsave.android

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import app.syncsave.core.mobile.Account
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.AppConfig
import app.syncsave.core.mobile.Pairing
import java.util.concurrent.Executors

enum class Screen { LOADING, WELCOME, PAIR, HOME, SETTINGS, RENAME, ACCOUNT, UNPAIR, ABOUT }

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
)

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
        worker.execute {
            if (mine != turn) return@execute
            val result = runCatching { work(core ?: App(config()).also { core = it }) }
            main.post {
                if (mine != turn) return@post
                result.fold(answer) { show(model.copy(busy = false, problem = "android.error.generic")) }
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
            it.account()
        }) {
            if (it.problem.isNotEmpty()) {
                show(model.copy(busy = false, problem = it.problem))
            } else if (it.linked) {
                home(it)
                refresh()
            } else {
                show(Model(Screen.WELCOME))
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
        show(Model(Screen.HOME, notice = notice, capitals = model.capitals).with(a))

    /** The activity shows: what waited goes on. */
    fun started(wasPairing: Boolean) {
        visible = true
        when (model.screen) {
            Screen.LOADING -> pairAtStart = wasPairing
            Screen.PAIR -> if (!model.busy) pollPairing()
            Screen.HOME -> if (!model.busy) refresh()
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
                it.removed || !it.linked -> show(Model(Screen.WELCOME, notice = "android.removed"))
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
                show(Model(Screen.WELCOME, notice = "android.unpaired"))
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
        show(Model(Screen.PAIR, busy = true))
        call({ it.join() }, ::paired)
    }

    private fun pollPairing() {
        if (visible && model.screen == Screen.PAIR) call({ it.pollJoin() }, ::paired)
    }

    private fun paired(p: Pairing) {
        val known = model.code != null
        when {
            p.linked -> {
                show(Model(Screen.HOME, linked = true, name = p.deviceName, notice = "console.linked"))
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
        if (!it.linked && model.linked) show(Model(Screen.WELCOME))
    }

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
                show(Model(Screen.WELCOME))
                settle { it.cancelJoin() }
            }
            Screen.SETTINGS -> show(left.copy(screen = Screen.HOME, busy = false, problem = null, notice = null))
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
