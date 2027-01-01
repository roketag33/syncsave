package app.syncsave.android

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.AbsoluteSizeSpan
import android.text.style.ForegroundColorSpan
import android.text.style.TypefaceSpan
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Space
import android.widget.TextView
import android.window.OnBackInvokedCallback
import android.window.OnBackInvokedDispatcher
import app.syncsave.core.mobile.Mobile
import java.text.DateFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Date
import java.util.Locale

/** The screens ECR-50 to ECR-53 and ECR-56, for a gamepad and for a finger. */
class MainActivity : Activity() {
    private lateinit var ui: Ui
    private lateinit var texts: Texts
    private val session get() = (application as SyncSaveApp).session

    /** The session this activity shows, and what shows it. */
    private var attached: Session? = null
    private val shows: (Model) -> Unit = { render(it) }
    private val clock = Handler(Looper.getMainLooper())
    private var countdown: TextView? = null
    private var progress: TextView? = null
    private var shown: Model? = null
    private var backCallback: Any? = null
    private var backRegistered = false

    /** The process died during a pairing: it starts again, with a new code. */
    private var wasPairing = false

    /** The player opens SyncSave: Android does not show its screen again after
     *  a rotation, nor after it ended its process. */
    private var opened = false

    /** The emulator and the folder the picker of Android was opened for. */
    private var asked: Pair<String, String>? = null

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        wasPairing = saved?.getBoolean(PAIRING) == true
        opened = saved == null
        asked = saved?.getStringArray(ASKED)?.let { it[0] to it[1] }
        ui = Ui(this)
        texts = Texts(this)
        window.setDecorFitsSystemWindows(false)
        window.decorView.background = Night(ui)
        if (Build.VERSION.SDK_INT >= 33) backCallback = OnBackInvokedCallback { session.back() }
    }

    override fun onStart() {
        super.onStart()
        window.insetsController?.hide(WindowInsets.Type.statusBars())
        attached = session.also { it.listener = shows }
        session.started(wasPairing, opened)
        wasPairing = false
        opened = false
        render(session.model)
        tick()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        session.openedByPlayer()
    }

    override fun onStop() {
        super.onStop()
        clock.removeCallbacksAndMessages(null)
        // Another activity may already show the session: Android stops the one
        // it replaces late.
        attached?.takeIf { it.listener === shows }?.let {
            it.listener = null
            it.stopped()
        }
        attached = null
    }

    /** Not only visible: the one application the player acts on. */
    override fun onTopResumedActivityChanged(isTop: Boolean) {
        super.onTopResumedActivityChanged(isTop)
        attached?.top(isTop)
    }

    override fun onSaveInstanceState(out: Bundle) {
        super.onSaveInstanceState(out)
        out.putBoolean(PAIRING, session.model.screen == Screen.PAIR)
        asked?.let { (app, role) -> out.putStringArray(ASKED, arrayOf(app, role)) }
    }

    // The gamepad and the back gesture.

    override fun dispatchKeyEvent(event: KeyEvent): Boolean = when (event.keyCode) {
        KeyEvent.KEYCODE_BUTTON_A -> super.dispatchKeyEvent(
            KeyEvent(event.downTime, event.eventTime, event.action, KeyEvent.KEYCODE_DPAD_CENTER, event.repeatCount),
        )
        KeyEvent.KEYCODE_BUTTON_B -> {
            if (event.action == KeyEvent.ACTION_UP && !event.isCanceled) session.back()
            true
        }
        else -> super.dispatchKeyEvent(event)
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        @Suppress("DEPRECATION")
        if (!session.back()) super.onBackPressed()
    }

    /** From Android 13, the system asks before the gesture whether the
     *  application handles it. */
    private fun handleBack(handled: Boolean) {
        if (Build.VERSION.SDK_INT < 33 || handled == backRegistered) return
        val callback = backCallback as OnBackInvokedCallback
        if (handled) onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, callback)
        else onBackInvokedDispatcher.unregisterOnBackInvokedCallback(callback)
        backRegistered = handled
    }

    // The screens.

    private fun t(key: String, vararg args: Pair<String, Any>) = texts.get(key, *args)

    private fun render(m: Model) {
        val before = shown
        val focused = currentFocus?.tag
        shown = m
        countdown = null
        progress = null
        val content = ui.column()
        val side = ui.dp(20)
        val camp = m.screen == Screen.PLAYERS
        // The camp goes from one side to the other.
        if (camp) content.setPadding(0, ui.dp(14), 0, 0) else content.setPadding(side, ui.dp(14), side, ui.dp(8))
        val root = ui.column()
        when (m.screen) {
            Screen.LOADING -> loading(content, m)
            Screen.WELCOME -> welcome(content, m)
            Screen.PAIR -> pair(content, m)
            Screen.HOME -> home(content, m)
            Screen.SETTINGS -> settings(content, m)
            Screen.RENAME -> rename(content, m)
            Screen.ACCOUNT -> account(content, m)
            Screen.UNPAIR -> unpair(content, m)
            Screen.ABOUT -> about(content)
            Screen.EMULATORS -> emulators(content, m)
            Screen.FOLDER -> folder(content, m)
            Screen.GAMES -> games(content, m)
            Screen.GAME -> game(content, m)
            Screen.GATE -> gate(content, m)
            Screen.CONFLICT -> conflict(content, m)
            Screen.NEW_SAVE -> newSave(content, m)
            Screen.PLAYERS -> players(content, m, root)
            Screen.MISSING -> missing(content, m)
            Screen.UPDATE -> update(content, m)
        }
        if (ui.landscape && m.screen in PLAIN && (m.screen != Screen.GAME || m.game?.status != "known")) {
            // On a screen almost square, what a short screen says stands a
            // little above the middle rather than under the title.
            content.addView(View(this), 1, LinearLayout.LayoutParams(MATCH_PARENT, 0, 1f))
            content.addView(View(this), LinearLayout.LayoutParams(MATCH_PARENT, 0, 2f))
        }
        val scroll = ScrollView(this).apply {
            isFillViewport = true
            isFocusable = false
            isVerticalFadingEdgeEnabled = true
            addView(content)
        }
        root.addView(scroll, LinearLayout.LayoutParams(MATCH_PARENT, 0, 1f))
        root.addView(help(m), ui.full())
        root.setOnApplyWindowInsetsListener { v, insets ->
            val bars = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout())
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }
        setContentView(root)
        handleBack(!m.first)
        if (m.screen == Screen.PAIR || m.screen == Screen.UPDATE) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)

        // The focus stays where it was; a new screen or a new failure puts it
        // on the action to take.
        // A new step of the gate, or the emulators just found, is a new screen.
        val titles = m.titles
        val listed = m.screen == Screen.HOME && titles.isNotEmpty()
        val same = before?.screen == m.screen && before.gate?.step == m.gate?.step && before.updating == m.updating && before.renaming == m.renaming &&
            !(m.screen == Screen.EMULATORS && before.busy) && (before.linkedApp?.read == m.linkedApp?.read || m.screen != Screen.GAMES) &&
            (m.screen != Screen.HOME || before.titles.isEmpty() == titles.isEmpty()) && (listed || m.problem == null || before.problem != null)
        // Back from a game: on that one.
        val left = before?.game?.takeIf { listed && before.screen == Screen.GAME }
        val back = left?.let { g -> titles.indexOfFirst { (_, it) -> it.adapter == g.adapter && it.ref == g.ref } } ?: -1
        val first = (if (back >= 0) listOf("title-$back") else if (m.problem != null && !listed) listOf("retry") else first(m))
            .firstNotNullOfOrNull { root.findViewWithTag<View>(it) } ?: firstButton(root)
        first?.isFocusedByDefault = true
        ((if (same && focused != null) root.findViewWithTag<View>(focused) else null) ?: first)?.requestFocus()
        updateCountdown()
    }

    private fun firstButton(root: View): View? = root.getFocusables(View.FOCUS_DOWN).firstOrNull { it is Choice }

    /** The buttons a screen puts the ring on: the first it has. */
    private fun first(m: Model): List<String> = when (m.screen) {
        // One press is enough for the one who played last, or just got a name.
        Screen.PLAYERS -> listOf("player-${m.named}", "player-${m.player}")
        Screen.HOME -> {
            val waits = m.titles.indexOfFirst { it.second.state == "conflict" }
            val last = m.titles.indexOfFirst { (app, g) -> Session.key(app, g.adapter, g.title) == session.lastGame }
            listOf(waits, last, 0).filter { it >= 0 }.map { "title-$it" } + m.folders.map { "app-${it.id}" } + "find"
        }
        Screen.MISSING -> m.folders.map { "app-${it.id}" } + "find"
        Screen.GAME -> listOf("choose", "save-${m.game?.playthroughs?.find { it.active }?.id}", "save-", "done", "show", "unignore")
        else -> FIRST[m.screen].orEmpty()
    }

    private fun help(m: Model): View = ui.row().apply {
        gravity = Gravity.END
        setPadding(ui.dp(20), ui.dp(2), ui.dp(20), ui.dp(8))
        val line = listOfNotNull(
            t("console.help.confirm", "button" to "A"),
            t("console.help.back", "button" to "B").takeIf { !m.first },
        )
        addView(ui.body(line.joinToString("      "), 17, Colors.MIST))
    }

    /** The title of a screen, and the way back for the finger. */
    private fun header(into: LinearLayout, title: String, back: String?) =
        header(into, ui.title(title, 36), back?.let { ui.button("back", it) { session.back() } })

    private fun header(into: LinearLayout, title: View, action: View?) {
        val row = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
        row.addView(title, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        if (action != null) row.addView(action, ui.wrap().apply { marginStart = ui.dp(12) })
        into.addView(row, ui.full())
    }

    /** What a screen reader says of a view made of several texts. */
    private fun said(vararg parts: String) = parts.filter { it.isNotEmpty() }.joinToString(", ")

    /** What just happened, what went wrong, what goes on. */
    private fun messages(into: LinearLayout, m: Model, again: String = t("android.retry")) {
        m.problem?.let {
            val panel = ui.panel(Colors.ERROR, ui.row())
            panel.addView(ui.title("!", 27, Colors.ERROR), ui.wrap().apply { marginEnd = ui.dp(12) })
            // Where SyncSave tries again by itself, it says so.
            panel.addView(ui.body(t(if (session.goesOn(m)) "android.offline.waiting" else it)), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            panel.accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
            into.addView(panel, ui.full(10))
            into.addView(ui.button("retry", again, main = true) {
                if (m.screen == Screen.FOLDER) pick() else session.retry()
            }, ui.full(8))
        }
        m.notice?.let {
            val panel = ui.panel(Colors.RIM)
            panel.addView(ui.body(t(it, "games" to m.received)))
            panel.accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
            into.addView(panel, ui.full(10))
        }
        if (m.busy) into.addView(ui.body(t("console.loading"), color = Colors.MIST), ui.full(10))
    }

    /** Two columns in landscape, one in portrait. */
    private fun columns(into: LinearLayout, leftShare: Float, top: Boolean = false, build: (left: LinearLayout, right: LinearLayout) -> Unit) {
        val left = ui.column()
        val right = ui.column()
        build(left, right)
        if (ui.landscape) {
            // In the middle of what the title leaves, on a screen almost square.
            val row = Columns(this).apply { gravity = if (top || ui.height * 10 < ui.width * 7) Gravity.TOP else Gravity.CENTER_VERTICAL }
            row.addView(left, LinearLayout.LayoutParams(0, WRAP_CONTENT, leftShare).apply { marginEnd = ui.dp(20) })
            row.addView(right, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1 - leftShare))
            into.addView(row, ui.full(8).apply { weight = 1f })
        } else {
            into.addView(left, ui.full(8))
            into.addView(right, ui.full(12))
        }
    }

    private fun loading(into: LinearLayout, m: Model) {
        into.gravity = Gravity.CENTER_VERTICAL
        messages(into, m)
    }

    private fun languageButton(m: Model) =
        ui.button("language", t("console.settings.language", "value" to t("language.${texts.language}"))) {
            texts.language = texts.next()
            render(m)
        }

    private fun welcome(into: LinearLayout, m: Model) {
        header(into, t("console.welcome.title"), null)
        columns(into, 0.42f) { left, right ->
            left.addView(ui.art("step-1", ui.width, ui.height * 2 / 5), ui.wrap())
            left.addView(ui.body(t("android.welcome.intro")), ui.full(8))
            messages(right, m)
            right.addView(ui.button("join", t("account.join"), main = m.problem == null) { session.join() }, ui.full())
            right.addView(ui.button("start", t("account.start")) { session.create() }, ui.full(6))
            right.addView(languageButton(m), ui.full(6))
            right.addView(ui.body(t("android.welcome.name", "name" to Build.MODEL), 17, Colors.MIST), ui.full(6))
        }
    }

    private fun pair(into: LinearLayout, m: Model) {
        header(into, t("console.pairing.title"), t("android.cancel"))
        columns(into, 0.64f) { left, right ->
            left.addView(ui.body(t("pairing.show", "url" to session.pairPlace)), ui.full())
            if (m.code != null) {
                // The whole code on one line: its 9 signs take 5 times its size.
                val room = (ui.width / ui.dp(1) - 40) * (if (ui.landscape) 0.64f else 1f)
                left.addView(
                    ui.title(m.code, minOf(63, (room / 5.2f).toInt())).apply {
                        tag = "code"
                        letterSpacing = 0.06f
                        contentDescription = m.code.toList().joinToString(" ")
                    },
                    ui.full(10),
                )
                val line = ui.body("", color = Colors.MIST)
                countdown = line
                left.addView(line, ui.full(4))
            } else if (!m.busy) {
                left.addView(ui.body(t("android.pair.no_code"), color = Colors.MIST), ui.full(10))
            }
            messages(left, m)
            left.addView(ui.body(t("android.pair.where"), 17, Colors.MIST), ui.full(10))
            right.gravity = Gravity.CENTER_HORIZONTAL
            if (session.pairUrl.isNotEmpty()) {
                right.addView(QrView(this, session.pairUrl, ui.dp(190)).apply { contentDescription = session.pairPlace }, ui.wrap())
            }
        }
    }

    private fun licence(m: Model) = t(m.licence, "n" to m.licenceDays)

    // Who plays, then a game, then a save.

    private fun nameOf(m: Model, p: Player) = p.name.ifEmpty { t("android.players.unnamed", "n" to m.players.indexOf(p) + 1) }

    private fun nameOf(p: Playthrough) = p.name.ifEmpty { t("android.saves.first") }

    private fun playing(m: Model) = m.players.find { it.id == m.player } ?: Player("", "").takeIf { m.players.isEmpty() } ?: m.players.first()

    private fun nameOfPlayer(m: Model) = if (m.players.isEmpty()) t("android.players.unnamed", "n" to 1) else nameOf(m, playing(m))

    /** Who plays, always at the same place, and the way to someone else; then
     *  what this screen is about, and what it leads to. */
    private fun bar(into: LinearLayout, m: Model, about: String?, action: View) {
        val row = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
        val who = RowButton(ui, Colors.RIM, Colors.SLOT).apply {
            tag = "who"
            setPadding(ui.dp(10), ui.dp(6), ui.dp(14), ui.dp(6))
            setOnClickListener { session.players() }
            contentDescription = said(nameOfPlayer(m), t("android.players.change"))
        }
        who.addView(Art(this, Travellers.of(this, playing(m).rank), ui.dp(40), ui.dp(40)), ui.wrap())
        val wide = about == null && ui.width >= ui.dp(560)
        val name = ui.short(ui.title(nameOfPlayer(m), 27)).apply { maxWidth = if (about == null && !wide) ui.width / 3 else ui.width / 4 }
        who.addView(name, ui.wrap().apply { marginStart = ui.dp(10) })
        if (wide) who.addView(ui.body(t("android.players.change"), 17, Colors.MIST), ui.wrap().apply { marginStart = ui.dp(12) })
        row.addView(who, ui.wrap())
        val middle = if (about == null) Space(this) else ui.short(ui.body(about, 20, strong = true), 2)
        row.addView(middle, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(12) })
        row.addView(action, ui.wrap().apply { marginStart = ui.dp(12) })
        into.addView(row, ui.full())
    }

    private fun home(into: LinearLayout, m: Model) {
        bar(into, m, null, ui.button("settings", t("console.settings.title")) { session.open(Screen.SETTINGS) })
        if (m.folders.isEmpty()) return empty(into, m)
        val name = nameOfPlayer(m)
        val title = t(if (name.first().lowercaseChar() in VOWELS) "android.games.of_vowel" else "android.games.of", "name" to name)
        into.addView(ui.short(ui.title(title, if (title.length > 26) 27 else 36), 2), ui.full(10))
        val state = overall(m)
        into.addView(ui.body(t(state), 18, if (state == "console.global.ok") Colors.OK else Colors.MIST), ui.full(2))
        messages(into, m)
        if (m.licencePaused) into.addView(ui.body(licence(m)), ui.full(8))
        if (m.update.isNotEmpty()) updateLine(into)
        // What an emulator asks of the player.
        val asking = m.folders.filter { l -> l.failure != null || l.profiles.isNotEmpty() || l.games.any { it.status == "confirm" } }
        for (l in asking) into.addView(ui.button("app-${l.id}", summary(m, l)) { session.emulator(l.id) }, ui.full(8))
        val titles = m.titles
        val twice = titles.groupingBy { it.second.name }.eachCount()
        titles.forEachIndexed { i, (app, g) ->
            into.addView(titleRow(i, app, g, nameOf(m, app).takeIf { twice[g.name] != 1 }), ui.full(8))
        }
        if (titles.isEmpty() && asking.isEmpty() && m.folders.all { it.read }) into.addView(ui.body(t("android.games.missing_body")), ui.full(12))
        val missing = ui.button("missing", t("android.games.missing")) { session.open(Screen.MISSING) }
        val sync = ui.button("sync", t("console.home.sync_now")) { session.syncNow() }
        if (ui.landscape) {
            val row = ui.row()
            row.addView(missing, ui.wrap())
            row.addView(sync, ui.wrap().apply { marginStart = ui.dp(8) })
            into.addView(row, ui.full(10))
        } else {
            into.addView(missing, ui.full(10))
            into.addView(sync, ui.full(6))
        }
        if (!m.licencePaused) into.addView(ui.body(licence(m), 17, Colors.MIST), ui.full(8))
    }

    private fun updateLine(into: LinearLayout) {
        into.addView(ui.body(t("android.update.ready"), 18), ui.full(8))
        into.addView(ui.button("update", t("android.update.start")) { session.update() }, ui.full(6))
    }

    /** No emulator linked yet: one thing to do. */
    private fun empty(into: LinearLayout, m: Model) = columns(into, 0.46f) { left, right ->
        left.addView(ui.art("rest", ui.width, ui.height * 2 / 5), ui.wrap())
        left.addView(ui.body(licence(m), color = if (m.licencePaused) Colors.SNOW else Colors.MIST), ui.full(6))
        messages(right, m)
        if (m.update.isNotEmpty()) updateLine(right)
        right.addView(ui.body(t("android.home.saves_body"), 21), ui.full(if (m.problem == null) 0 else 8))
        right.addView(ui.button("find", t("android.home.find"), main = m.problem == null) { session.emulators() }, ui.full(10))
        right.addView(ui.button("check", t("android.home.check")) { session.refresh(true) }, ui.full(6))
    }

    /** A game: how many saves it has, and the one it opens. */
    private fun titleRow(i: Int, app: String, g: Game, emulator: String?): View {
        val row = RowButton(ui).apply {
            tag = "title-$i"
            setOnClickListener { session.game(app, g) }
        }
        val saves = maxOf(1, g.playthroughs.size)
        val count = if (saves == 1) t("android.saves.one") else t("android.saves.other", "n" to saves)
        val left = ui.column()
        left.addView(ui.short(ui.title(title(g), 27), 2))
        left.addView(ui.body(listOfNotNull(count, emulator).joinToString(" · "), 17, Colors.MIST), ui.full(3))
        val right = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
        val said = ui.column()
        if (g.state in LOUD) {
            said.addView(ui.body(t(g.label), 18, if (g.state == "failed") Colors.ERROR else Colors.SNOW, strong = true))
        } else {
            val now = g.playthroughs.find { it.active }
            right.addView(ui.art("save", ui.dp(22), ui.dp(22)), ui.wrap().apply { marginEnd = ui.dp(10) })
            said.addView(ui.short(ui.body(now?.let(::nameOf) ?: t("android.saves.first"), 18, Colors.SAVE, strong = true)))
            val last = now?.let(::lastSaved).orEmpty()
            if (last.isNotEmpty()) said.addView(ui.short(ui.body(last, 17, Colors.MIST)), ui.full())
        }
        right.addView(said, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        if (ui.width >= ui.dp(520)) {
            row.addView(left, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1.25f))
            row.addView(right, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(12) })
        } else {
            left.addView(right, ui.full(6))
            row.addView(left, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        }
        row.addView(ui.title("›", 36, Colors.RIM), ui.wrap().apply { marginStart = ui.dp(10) })
        return row
    }

    /** When a save was made and where, as the player says it: "yesterday,
     *  9:14 PM, here". "" when the account does not tell. */
    private fun lastSaved(p: Playthrough): String {
        if (p.saved == 0L) return ""
        val locale = Locale.forLanguageTag(texts.language)
        val at = Instant.ofEpochMilli(p.saved).atZone(ZoneId.systemDefault())
        val today = LocalDate.now()
        val write = { pattern: String -> DateTimeFormatter.ofPattern(pattern, locale).format(at) }
        val time = write(when (texts.language) {
            "fr" -> "H 'h' mm"
            "en" -> "h:mm a"
            else -> "H:mm"
        })
        val day = if (texts.language == "en") "MMMM d" else "d MMMM"
        val said = when (ChronoUnit.DAYS.between(at.toLocalDate(), today)) {
            0L -> t("android.when.today", "time" to time)
            1L -> t("android.when.yesterday", "time" to time)
            in 2L..6L -> "${write("EEEE")}, $time"
            else -> write(if (ChronoUnit.DAYS.between(at.toLocalDate(), today) in 0..300) day else if (texts.language == "en") "$day, yyyy" else "$day yyyy")
        }
        return when {
            p.here -> t("android.when.here", "when" to said)
            p.device.isNotEmpty() -> t("android.when.from", "when" to said, "device" to p.device)
            else -> said
        }
    }

    /** A game that does not show: its emulator, known or not. */
    private fun missing(into: LinearLayout, m: Model) {
        header(into, t("android.games.missing"), t("android.back"))
        messages(into, m)
        into.addView(ui.body(t("android.games.missing_body")), ui.full(8))
        for (l in m.folders) into.addView(ui.button("app-${l.id}", summary(m, l)) { session.emulator(l.id) }, ui.full(8))
        into.addView(ui.button("find", t("android.home.add")) { session.emulators() }, ui.full(8))
    }

    /** What matters most among the states of the games. */
    private fun overall(m: Model): String {
        val games = m.folders.flatMap { it.games }
        val states = games.map { it.state }
        return when {
            m.folders.isEmpty() -> "android.home.saves_body"
            m.scanning -> "android.home.syncing"
            m.folders.any { it.failure != null } || "failed" in states -> "console.global.attention"
            "conflict" in states -> "android.home.conflict"
            m.folders.any { l -> l.games.any { it.pending } && m.emulators.any { it.id == l.id && it.installed != null } } -> "android.home.pending"
            m.licencePaused -> "console.global.paused"
            m.problem == "android.error.offline" || "unverified" in states -> "console.global.offline"
            "local_changes" in states || "upload_pending" in states || "behind" in states -> "android.home.waiting"
            m.folders.any { it.read } -> "console.global.ok"
            else -> "android.home.syncing"
        }
    }

    /** Before the game (ECR-53): one thing to do at a time. */
    private fun gate(into: LinearLayout, m: Model) {
        val g = m.gate ?: return
        val name = nameOf(m, g.app)
        val chosen = g.chosen
        val title = if (chosen != null) chosen.game else if (g.play) t("android.home.play", "name" to name) else t("android.gate.receive")
        header(into, ui.short(ui.title(title, if (title.length > 26) 27 else 36), 2), ui.button("back", t(if (m.busy) "android.cancel" else "android.back")) { session.back() })
        val say = { title: String?, body: String ->
            if (title != null) into.addView(ui.title(title, 27, Colors.SAVE), ui.full(8))
            into.addView(ui.body(body, 21), ui.full(6))
        }
        // The folder holds another save than the one chosen: playing goes on
        // with that one, by its name, and only because the player asks.
        val other = chosen != null && g.refused.isNotEmpty() && g.held?.id != chosen.id
        val anyway = { key: String, main: Boolean ->
            val held = g.held
            if (g.play && !other) into.addView(ui.button("here", t(key), main) { session.playAnyway() }, ui.full(8))
            if (other && held != null) into.addView(ui.button("here", t("android.gate.play_held", "save" to nameOf(held))) { session.playAnyway() }, ui.full(8))
        }
        when (g.step) {
            Step.FETCH -> say(null, if (chosen != null) t("android.gate.placing", "save" to chosen.name) else t(if (g.play) "gate.fetching" else "android.home.syncing"))
            Step.CLOSE -> {
                say(
                    t(if (g.asked) "android.gate.still" else "android.gate.close_title", "name" to name),
                    if (other) t("android.gate.close_save", "name" to name, "save" to chosen.name)
                    else t("android.gate.close_body", "name" to name, "games" to g.games),
                )
                into.addView(ui.body(t("android.gate.close_how")), ui.full(6))
                into.addView(ui.button("close", t("android.gate.close", "name" to name), main = true) { leave(session.closing()) }, ui.full(10))
                if (g.offer) {
                    into.addView(ui.body(t("android.gate.usage", "name" to name), 18, Colors.MIST), ui.full(10))
                    into.addView(ui.button("usage", t("android.gate.usage_open")) { leave(session.usage()) }, ui.full(6))
                }
                if (g.play && !other) into.addView(ui.body(t("android.gate.without_body"), 18, Colors.MIST), ui.full(10))
                anyway("android.gate.without", false)
            }
            Step.CONFLICT -> {
                say(t("android.gate.conflict_title", "games" to g.games), t("android.why.conflict"))
                g.conflict?.let { (id, game) ->
                    into.addView(ui.button("choose", t("android.conflict.choose"), main = true) { session.decide(id, game, Gate(g.app, g.play, chosen = chosen)) }, ui.full(8))
                }
                anyway("android.gate.here", false)
            }
            Step.FAILED -> {
                say(t("android.gate.failed_title", "games" to g.games), t(g.why))
                into.addView(ui.button("retry", t("android.retry"), main = true) { session.retry() }, ui.full(10))
                anyway("android.gate.anyway", false)
            }
            Step.LIST -> if (g.doubt) {
                say(t("android.open.doubt"), t("android.open.doubt_body", "name" to name, "game" to chosen?.game.orEmpty()))
                into.addView(ui.body(t("android.gate.close_how")), ui.full(6))
                into.addView(ui.button("close", t("android.gate.close", "name" to name), main = true) { leave(session.closing()) }, ui.full(10))
            } else {
                say(t(if (g.returned) "android.open.doubt" else "android.open.title"), t("android.open.body", "name" to name, "game" to g.games.ifEmpty { chosen?.game.orEmpty() }))
                into.addView(ui.button("list", t("android.open.list", "name" to name), main = true) { session.openList() }, ui.full(10))
            }
            Step.HELD -> {
                val why = when (g.refused) {
                    Mobile.RefusedOffline -> "android.held.offline"
                    Mobile.RefusedUnsent -> "android.held.unsent"
                    Mobile.RefusedLicence -> "android.held.licence"
                    // Android does not show this emulator: it cannot be closed from here.
                    Mobile.RefusedOpen -> "android.why.unseen"
                    else -> g.why.takeIf { it.startsWith("android.why.write") || it == "android.why.first_launch" } ?: "android.held.failed"
                }
                say(t("android.gate.held_title", "save" to chosen?.name.orEmpty()), t(why))
                into.addView(ui.button("retry", t("android.retry"), main = true) { session.retry() }, ui.full(10))
                anyway("android.gate.anyway", false)
            }
        }
        m.notice?.let { into.addView(ui.body(t(it), color = Colors.ERROR), ui.full(8)) }
    }

    /** The update of SyncSave: one press, and what happens next is said. */
    private fun update(into: LinearLayout, m: Model) {
        val back = when (m.updating) {
            UpdateStep.INSTALL -> null
            UpdateStep.FAILED -> t("android.back")
            else -> t("android.cancel")
        }
        header(into, t("android.update.title"), back)
        val next = t(if (m.updateAsks) "android.update.confirm" else "android.update.closing")
        when (m.updating) {
            UpdateStep.ALLOW -> {
                into.addView(ui.title(t("android.update.allow_title"), 27, Colors.SAVE), ui.full(8))
                into.addView(ui.body(t("android.update.allow_body"), 21), ui.full(6))
                into.addView(ui.button("allow", t("android.update.allow"), main = true) {
                    try {
                        startActivity(session.updatePermission())
                    } catch (_: ActivityNotFoundException) {
                        session.updateStuck()
                    }
                }, ui.full(10))
            }
            UpdateStep.DOWNLOAD -> {
                val line = ui.title("", 27, Colors.SAVE)
                progress = line
                into.addView(line, ui.full(8))
                into.addView(ui.body(next, 21), ui.full(6))
            }
            UpdateStep.INSTALL -> {
                into.addView(ui.title(t("android.update.installing"), 27, Colors.SAVE), ui.full(8))
                into.addView(ui.body(next, 21), ui.full(6))
            }
            UpdateStep.FAILED -> {
                into.addView(ui.body(t(m.updateProblem ?: Mobile.ProblemUpdate), 21), ui.full(8))
                into.addView(ui.button("retry", t("android.retry"), main = true) { session.update() }, ui.full(10))
            }
        }
        if (m.updating != UpdateStep.FAILED) into.addView(ui.body(t("android.update.keep"), 18, Colors.MIST), ui.full(10))
    }

    /** Goes to a page of Android. */
    private fun leave(page: Intent) {
        try {
            startActivity(page)
        } catch (_: ActivityNotFoundException) {
            session.notice("android.gate.no_settings")
        }
    }

    // The folders of the games (ECR-52).

    private fun nameOf(m: Model, id: String) = m.emulators.find { it.id == id }?.name ?: id

    private fun count(games: List<Game>) = when (games.size) {
        0 -> t("android.count.none")
        1 -> t("android.count.one")
        else -> t("android.count.other", "n" to games.size)
    }

    private fun followed(l: Linked) = l.games.filter { it.status != "ignored" }

    private fun summary(m: Model, l: Linked): String {
        val state = when {
            !l.read -> t("android.count.reading")
            l.failure != null -> t("console.global.failed")
            l.profiles.isNotEmpty() -> t("android.count.profile")
            l.games.any { it.state == "failed" } -> t("android.state.failed")
            l.games.any { it.status == "confirm" } -> t("android.count.confirm", "n" to l.games.count { it.status == "confirm" })
            l.games.any { it.state == "conflict" } -> t("android.state.conflict")
            l.games.any { it.pending } -> t("android.state.to_receive")
            else -> count(followed(l))
        }
        return t("android.count.line", "name" to nameOf(m, l.id), "state" to state)
    }

    private fun emulators(into: LinearLayout, m: Model) {
        // The question comes once it is known that there is one to ask.
        header(into, t(if (m.busy) "android.home.find" else "android.emulators.title"), t("android.back"))
        messages(into, m)
        if (m.busy) return
        val (here, elsewhere) = m.emulators.partition { it.installed != null }
        if (here.isEmpty()) into.addView(ui.body(t("android.emulators.none")), ui.full(8))
        here.forEachIndexed { i, e ->
            into.addView(ui.button("emulator-${e.id}", e.name, main = i == 0) { session.emulator(e.id) }, ui.full(8))
        }
        if (elsewhere.isEmpty()) return
        if (!m.others) {
            into.addView(ui.button("others", t("android.emulators.other")) { session.others() }, ui.full(8))
            return
        }
        if (here.isNotEmpty()) into.addView(ui.body(t("android.emulators.not_seen"), 17, Colors.MIST), ui.full(12))
        for (e in elsewhere) into.addView(ui.button("emulator-${e.id}", e.name) { session.emulator(e.id) }, ui.full(6))
    }

    private fun folder(into: LinearLayout, m: Model) {
        val emulator = m.emulator ?: return
        val games = m.role == Mobile.RoleGames
        header(into, emulator.name, t("android.back"))
        messages(into, m, t("android.folder.open"))
        into.addView(ui.body(t(if (games) "android.folder.games" else emulator.guide), 21, strong = true), ui.full(8))
        if (m.problem == null && !m.busy) {
            into.addView(ui.button("pick", t("android.folder.open"), main = true) { pick() }, ui.full(10))
        }
        val found = session.foundFolder()
        into.addView(ui.body(if (found != null) t("android.folder.ready", "folder" to found) else t("android.folder.how")), ui.full(10))
        if (m.only && !m.busy) into.addView(ui.button("others", t("android.emulators.other")) { session.others() }, ui.full(8))
        val promise = ui.panel()
        promise.addView(ui.body(t("android.folder.promise"), 18))
        into.addView(promise, ui.full(10))
    }

    /** Opens the picker of Android (E10-REQ-21); no path is ever typed. */
    private fun pick() {
        val m = session.model
        val emulator = m.emulator ?: return
        asked = emulator.id to m.role
        try {
            @Suppress("DEPRECATION")
            startActivityForResult(session.picker(), PICK)
        } catch (_: ActivityNotFoundException) {
            session.problem("android.error.no_picker")
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        val uri = data?.data
        val (app, role) = asked ?: return
        if (request == PICK && result == RESULT_OK && uri != null) session.picked(app, role, uri)
    }

    private fun games(into: LinearLayout, m: Model) {
        val emulator = m.emulator ?: return
        val l = m.linkedApp ?: return
        header(into, emulator.name, t("android.back"))
        if (l.profiles.isNotEmpty() && l.failure == null) return profiles(into, m, l)
        // Nothing to list: the whole width is for what to do.
        val list = if (l.failure == null) l.games else emptyList()
        val open = { into: LinearLayout ->
            if (emulator.installed != null) into.addView(ui.button("play-${emulator.id}", t("android.home.play", "name" to emulator.name)) { session.play(emulator.id) }, ui.full(6))
        }
        val build = { left: LinearLayout, right: LinearLayout? ->
            messages(left, m)
            val plain = m.problem == null
            when {
                m.scanning -> {
                    val line = ui.body("")
                    progress = line
                    left.addView(line, ui.full())
                    left.addView(ui.button("stop", t("android.scan.stop")) { session.stopScan() }, ui.full(8))
                }
                !l.read -> left.addView(ui.button("again", t("android.scan.again"), main = plain) { session.scan() }, ui.full())
                l.failure != null -> {
                    val panel = ui.panel(Colors.ERROR)
                    panel.addView(ui.title(t("console.global.failed"), 27, Colors.ERROR))
                    panel.addView(ui.body(t(l.failure, "name" to emulator.name)), ui.full(4))
                    left.addView(panel, ui.full())
                    left.addView(ui.button("allow", t("android.linked.allow"), main = plain) { session.folder(Mobile.RoleSaves) }, ui.full(8))
                }
                l.games.isEmpty() -> {
                    left.addView(ui.body(t(emulator.empty)), ui.full())
                    left.addView(ui.button("again", t("android.scan.again"), main = plain) { session.scan() }, ui.full(8))
                    open(left)
                    left.addView(ui.button("change", t("android.games.change")) { session.folder(Mobile.RoleSaves) }, ui.full(6))
                }
                else -> {
                    left.addView(ui.body(count(followed(l)), 21, strong = true), ui.full())
                    left.addView(ui.body(t(
                        if (l.needsGames) "android.games.need" else if (emulator.namedByGame) "android.games.all" else "android.games.linked",
                    )), ui.full(4))
                    if (l.needsGames) {
                        left.addView(ui.button("show", t("android.games.show"), main = plain) { session.folder(Mobile.RoleGames) }, ui.full(8))
                    } else {
                        left.addView(ui.button("done", t("android.games.done"), main = plain) { session.back() }, ui.full(8))
                    }
                    open(left)
                    left.addView(ui.button("again", t("android.scan.again")) { session.scan() }, ui.full(6))
                    left.addView(ui.button("change", t("android.games.change")) { session.folder(Mobile.RoleSaves) }, ui.full(6))
                }
            }
            list.forEachIndexed { i, g -> right?.addView(gameButton(i, g), ui.full(if (i == 0) 0 else 6)) }
        }
        if (list.isNotEmpty()) return columns(into, 0.46f, top = true, build)
        val whole = ui.column().apply { gravity = Gravity.CENTER_VERTICAL }
        build(whole, null)
        into.addView(whole, ui.full(8).apply { weight = 1f })
    }

    private fun title(g: Game) = g.name.ifEmpty { t("android.game.unnamed", "id" to g.ref) }

    private fun status(g: Game) = when (g.status) {
        "known" -> t(g.label.ifEmpty { "android.status.known" })
        "confirm" -> t("android.status.confirm")
        "ignored" -> t("android.status.ignored")
        else -> t("android.status.blocked")
    }

    /** The name of a game, and under it what is known of it, in words. */
    private fun gameButton(i: Int, g: Game): View {
        val text = SpannableStringBuilder(title(g)).append("\n")
        val from = text.length
        text.append(status(g))
        val color = colorOf(g)
        for (span in listOf(
            TypefaceSpan(Ui.face(this, "alegreya-sans-500")), AbsoluteSizeSpan(ui.dp(18)), ForegroundColorSpan(color),
        )) text.setSpan(span, from, text.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        return ui.button("game-$i", "") { session.game(session.model.app, g) }.apply { this.text = text }
    }

    /** Yellow is a save in its place, red a failure; the words say it too. */
    private fun colorOf(g: Game) = when {
        g.state == "failed" -> Colors.ERROR
        g.status == "known" && g.state in listOf("", "up_to_date") -> Colors.SAVE
        else -> Colors.MIST
    }

    private fun profiles(into: LinearLayout, m: Model, l: Linked) {
        into.addView(ui.title(t("android.profile.title"), 27), ui.full(8))
        into.addView(ui.body(t("android.profile.body")), ui.full(4))
        messages(into, m)
        l.profiles.forEachIndexed { i, p ->
            val text = if (p.saves == 1) t("android.profile.one", "n" to i + 1) else t("android.profile.other", "n" to i + 1, "saves" to p.saves)
            into.addView(ui.button("profile-$i", text) { session.profile(p) }, ui.full(8))
        }
    }

    private fun game(into: LinearLayout, m: Model) {
        val g = m.game ?: return
        if (g.status == "known") return saves(into, m, g)
        header(into, title(g), t("android.back"))
        messages(into, m)
        into.addView(ui.body(status(g), 21, colorOf(g).let { if (it == Colors.MIST) Colors.SNOW else it }, strong = true), ui.full(8))
        val text = when (g.status) {
            "confirm" -> t("android.game.confirm_body")
            "ignored" -> t("android.game.ignored_body")
            else -> t(g.message, *g.args.toList().toTypedArray())
        }
        into.addView(ui.body(text), ui.full(6))
        val plain = m.problem == null
        when (g.status) {
            "confirm" -> {
                into.addView(ui.button("show", t("android.games.show"), main = plain) { session.folder(Mobile.RoleGames) }, ui.full(12))
                into.addView(ui.button("confirm", t("android.game.confirm")) { session.confirm(g) }, ui.full(6))
                into.addView(ui.button("ignore", t("android.game.ignore")) { session.ignore(g) }, ui.full(6))
            }
            "ignored" -> into.addView(ui.button("unignore", t("android.game.unignore"), main = plain) { session.unignore(g) }, ui.full(12))
        }
    }

    /** The saves of a game, one place each: "Play" chooses one and opens the
     *  emulator on it. */
    private fun saves(into: LinearLayout, m: Model, g: Game) {
        bar(into, m, title(g), ui.button("back", t("android.back")) { session.back() })
        into.addView(ui.title(t(if (m.renaming) "android.saves.which" else "android.saves.title"), 36), ui.full(10))
        messages(into, m)
        val here = m.emulator?.installed != null
        val conflict = g.state == "conflict"
        if (!here) into.addView(ui.body(t("android.linked.gone", "name" to nameOf(m, m.app))), ui.full(6))
        else if (g.state in LOUD && g.why.isNotEmpty()) into.addView(ui.body(t(g.why)), ui.full(6))
        if (conflict) into.addView(ui.button("choose", t("android.conflict.choose"), main = true) { session.decide(m.app, g) }, ui.full(8))
        // Said before the press: the emulator shows its list, not this game.
        val direct = session.opensGame(m.app, g)
        if (here && !direct && !m.renaming) into.addView(ui.body(t("android.open.before", "name" to nameOf(m, m.app), "game" to title(g))), ui.full(6))
        // A memory card of several games has one place, without a name.
        val all = g.playthroughs.ifEmpty { listOf(Playthrough("", "", active = true, started = true)) }
        all.forEachIndexed { i, p -> into.addView(slot(m, g, i, p, here, conflict, direct), ui.full(8)) }
        if (g.title.isEmpty() || m.renaming) return
        if (all.size >= Mobile.MaxPlaythroughs) {
            into.addView(ui.body(t("android.library.too_many_playthroughs"), 18, Colors.MIST), ui.full(10))
        } else {
            val add = RowButton(ui, fill = Colors.DEEP).apply {
                tag = "add"
                setOnClickListener { session.newSave() }
            }
            add.addView(number("+", Colors.RIM), LinearLayout.LayoutParams(ui.dp(44), WRAP_CONTENT))
            add.addView(ui.title(t("android.saves.new"), 27, Colors.MIST), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(10) })
            into.addView(add, ui.full(8))
        }
        into.addView(ui.button("rename", t("android.saves.rename")) {
            if (all.size == 1) session.name(all[0]) else session.renaming(true)
        }, ui.wrap(8))
    }

    private fun number(text: String, color: Int) = ui.title(text, 54, color).apply { gravity = Gravity.CENTER_HORIZONTAL }

    private fun slot(m: Model, g: Game, i: Int, p: Playthrough, here: Boolean, conflict: Boolean, direct: Boolean): View {
        val row = ui.panel(if (p.active) Colors.SAVE else Colors.LINE, ui.row(), if (p.active) Colors.SLOT else Colors.BOARD)
        row.gravity = Gravity.CENTER_VERTICAL
        row.addView(number("${i + 1}", if (p.active) Colors.SAVE else Colors.RIM), LinearLayout.LayoutParams(ui.dp(if (i < 9) 34 else 54), WRAP_CONTENT))
        val text = ui.column()
        text.addView(ui.short(ui.title(nameOf(p), 27), 2))
        // What was just played may not have left yet.
        val begun = p.started || p.id == g.holds && g.label != "android.state.empty"
        val said = SpannableStringBuilder()
        if (p.active && g.playthroughs.size > 1) {
            said.append(t("android.saves.active"))
            said.setSpan(ForegroundColorSpan(Colors.SAVE), 0, said.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }
        val last = if (begun) lastSaved(p) else t("android.saves.not_started")
        if (last.isNotEmpty()) said.append(if (said.isEmpty()) last else " · $last")
        if (said.isNotEmpty()) text.addView(ui.body(said, 17, Colors.MIST), ui.full(3))
        row.addView(text, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(12); marginEnd = ui.dp(10) })
        if (m.renaming) {
            row.addView(ui.button("save-${p.id}", t("android.saves.rename"), main = p.active) { session.name(p) }, ui.wrap())
        } else if (here) {
            val play = if (direct) t("android.saves.play") else t("android.open.list", "name" to nameOf(m, m.app))
            // The name of an emulator leaves no room beside it on a screen held
            // upright.
            val below = !direct && !ui.landscape
            (if (below) text else row).addView(ui.button("save-${p.id}", play, main = p.active && !conflict && m.problem == null) {
                if (g.title.isEmpty()) session.play(m.app) else session.play(p, nameOf(p))
            }.apply { contentDescription = said(play, nameOf(p)) }, ui.wrap(if (below) 8 else 0))
        }
        return row
    }

    /** How the save just named begins: one press creates it, "Back" goes to
     *  its name and creates nothing. */
    private fun newSave(into: LinearLayout, m: Model) {
        val g = m.game ?: return
        header(into, t("android.saves.new"), t(if (m.busy) "android.cancel" else "android.back"))
        into.addView(ui.short(ui.title(m.draft.trim(), 27, Colors.SAVE), 2), ui.full(6))
        messages(into, m)
        if (m.busy) return
        into.addView(ui.body(t("android.begin.how"), 21), ui.full(10))
        val now = g.playthroughs.find { it.active }
        val way = { key: String, title: String, body: String, copied: Boolean ->
            RowButton(ui).apply {
                tag = key
                setOnClickListener { session.begin(copied) }
                val text = ui.column()
                text.addView(ui.short(ui.title(title, 27), 2))
                text.addView(ui.body(body, 17, Colors.MIST), ui.full(4))
                addView(text, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            }
        }
        val ways = listOfNotNull(
            way("zero", t("android.begin.zero"), t("android.begin.zero_body"), false),
            now?.takeIf { it.started }?.let { way("copy", t("android.begin.copy", "name" to nameOf(it)), t("android.begin.copy_body"), true) },
        )
        if (ui.landscape) {
            val row = ui.row()
            ways.forEachIndexed { i, v -> row.addView(v, LinearLayout.LayoutParams(0, MATCH_PARENT, 1f).apply { if (i > 0) marginStart = ui.dp(10) }) }
            into.addView(row, ui.full(8))
        } else {
            for (v in ways) into.addView(v, ui.full(8))
        }
        now?.let { into.addView(ui.short(ui.body(t("android.begin.kept", "name" to nameOf(it)), 18, Colors.MIST), 3), ui.full(12)) }
    }

    private fun lasted(ms: Long): String {
        val minutes = maxOf(1, ms / 60_000)
        return if (minutes < 60) "$minutes min" else "%d h %02d".format(minutes / 60, minutes % 60)
    }

    /** The versions of a game, side by side: none is recommended (INV-16). */
    private fun conflict(into: LinearLayout, m: Model) {
        val g = m.game ?: return
        header(into, t("android.conflict.title", "game" to title(g)), t("android.back"))
        messages(into, m)
        if (m.sides.isEmpty()) return
        val dates = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT, Locale.forLanguageTag(texts.language))
        val build = { into: LinearLayout, i: Int, s: Side ->
            val panel = ui.panel()
            panel.addView(ui.title(if (s.here) t("android.conflict.here") else t("android.conflict.from", "device" to s.device), 27))
            if (s.played > 0) panel.addView(ui.body(t("android.conflict.played", "duration" to lasted(s.played))), ui.full(4))
            if (s.received > 0) panel.addView(ui.body(t("android.conflict.received", "date" to dates.format(Date(s.received))), 18, Colors.MIST), ui.full(2))
            into.addView(panel, ui.full(if (i < 2) 0 else 8))
            if (!m.busy) into.addView(ui.button("take-$i", t("android.conflict.take"), main = false) { session.take(s) }, ui.full(6))
        }
        columns(into, 0.5f, top = true) { left, right -> m.sides.forEachIndexed { i, s -> build(if (i % 2 == 0) left else right, i, s) } }
        if (m.busy) return
        into.addView(ui.button("both", t(if (m.both) "android.conflict.both_on" else "android.conflict.both_off")) { session.both() }, ui.full(8))
        into.addView(ui.body(t(if (m.both) "android.conflict.both_body" else "android.conflict.left_body"), 18, Colors.MIST), ui.full(4))
    }

    /** Who plays, around the fire: the one who played last has the ring. */
    private fun players(into: LinearLayout, m: Model, root: View) {
        val side = ui.dp(20)
        val low = ui.height < ui.dp(440)
        val centered = { v: TextView, top: Int ->
            v.gravity = Gravity.CENTER_HORIZONTAL
            v.setPadding(side, 0, side, 0)
            into.addView(v, ui.full(top))
        }
        centered(ui.title(t(if (m.renaming) "android.players.which" else "android.players.title"), if (low) 36 else 54), if (low) 0 else 10)
        if (!m.renaming && !low) centered(ui.body(t("android.players.body"), 19, Colors.MIST), 4)
        val said = ui.column().apply { setPadding(side, 0, side, 0) }
        messages(said, m)
        if (said.childCount > 0) into.addView(said, ui.full())
        val people = m.players.map { p ->
            PersonButton(ui, p.rank, nameOf(m, p)).apply {
                tag = "player-${p.id}"
                setOnClickListener { if (m.renaming) session.name(p) else session.play(p) }
            }
        } + listOfNotNull(
            PersonButton(ui, null, t("android.players.new")).apply {
                tag = "add"
                setOnClickListener { session.newPlayer() }
            }.takeIf { !m.renaming && m.players.size < Mobile.MaxProfiles },
        )
        val scene = Scene(ui)
        root.background = scene
        lateinit var camp: Camp
        val stand = { feet: Int, scale: Int ->
            var y = feet
            var v: View = camp
            while (v !== root) {
                val parent = v.parent as? View ?: break
                y += v.top - parent.scrollY
                v = parent
            }
            scene.stand(y, scale)
        }
        camp = Camp(ui, people) { feet, scale -> stand(feet, scale) }
        into.addView(camp, LinearLayout.LayoutParams(MATCH_PARENT, 0, 1f))
        into.addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
            override fun onViewAttachedToWindow(v: View) {
                (into.parent as? View)?.setOnScrollChangeListener { _, _, _, _, _ -> camp.again() }
            }

            override fun onViewDetachedFromWindow(v: View) {}
        })
        if (m.renaming || m.players.isEmpty()) return
        val alone = m.players.singleOrNull()
        val name = ui.button("rename", t(if (alone != null && alone.name.isEmpty()) "android.players.give_name" else "android.players.rename")) {
            if (alone != null) session.name(alone) else session.renaming(true)
        }
        into.addView(name, ui.wrap(6).apply { gravity = Gravity.CENTER_HORIZONTAL })
    }

    private fun settings(into: LinearLayout, m: Model) {
        header(into, t("console.settings.title"), t("android.back"))
        messages(into, m)
        into.addView(ui.body(licence(m)), ui.full(8))
        into.addView(ui.button("name", t("android.settings.name", "name" to m.name)) { session.open(Screen.RENAME) }, ui.full(8))
        into.addView(languageButton(m), ui.full(6))
        val on = session.savesInBackground
        into.addView(ui.button("background", t(if (on) "android.settings.background_on" else "android.settings.background_off")) {
            session.saveInBackground(!on)
            render(session.model)
        }, ui.full(6))
        if (session.updatesItself) {
            val alone = session.updatesAlone
            into.addView(ui.button("updates", t(if (alone) "android.settings.updates_on" else "android.settings.updates_off")) {
                session.updateAlone(!alone)
                render(session.model)
            }, ui.full(6))
        }
        into.addView(ui.button("account", t("android.settings.account")) { session.open(Screen.ACCOUNT) }, ui.full(6))
        into.addView(ui.button("about", t("android.settings.about")) { session.open(Screen.ABOUT) }, ui.full(6))
        into.addView(ui.button("unpair", t("console.settings.unpair")) { session.open(Screen.UNPAIR) }, ui.full(6))
    }

    /** A keyboard of its own: the ones of Android ask for a finger. */
    private fun rename(into: LinearLayout, m: Model) {
        val what = t(when (m.naming) {
            Naming.DEVICE -> "android.rename.title"
            Naming.PLAYER -> "android.players.ask"
            Naming.SAVE, Naming.NEW_SAVE -> "android.name.ask"
        })
        val title = if (m.naming == Naming.NEW_SAVE) t("android.saves.new") else what
        val field = ui.panel(Colors.RIM)
        // Everything at once on a low screen: the name takes the place of the title.
        val low = ui.landscape && ui.height < ui.dp(480)
        if (low || title != what) field.addView(ui.body(what, 17, Colors.MIST))
        field.addView(ui.title(m.draft + "_", 27))
        field.contentDescription = said(what, m.draft)
        if (low) {
            header(into, field, ui.button("back", t("android.cancel")) { session.back() })
            messages(into, m)
        } else {
            header(into, title, t("android.cancel"))
            messages(into, m)
            into.addView(field, ui.full(8))
        }
        val wide = ui.landscape
        val letters = if (wide) listOf("0123456789-.'", "ABCDEFGHIJKLM", "NOPQRSTUVWXYZ")
        else listOf("0123456789", "ABCDEFGHIJ", "KLMNOPQRST", "UVWXYZ-.'")
        // The letters of the names of this language.
        val keys = letters + listOfNotNull(ACCENTS[texts.language])
        for (line in keys) {
            val row = ui.row()
            for (c in line) {
                val key = if (m.capitals) c.toString() else c.lowercase()
                row.addView(
                    ui.button("key-${c.code}", key) { session.type(key) }.apply {
                        gravity = Gravity.CENTER
                        minHeight = ui.dp(if (low) 42 else 48)
                        setPadding(0, ui.dp(if (low) 5 else 8), 0, ui.dp(if (low) 5 else 8))
                    },
                    LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f),
                )
            }
            into.addView(row, ui.full(2))
        }
        var last = ui.row()
        val add = { key: String, text: String, main: Boolean, action: () -> Unit ->
            last.addView(
                ui.button(key, text, main, action).apply {
                    gravity = Gravity.CENTER
                    setPadding(ui.dp(6), ui.dp(12), ui.dp(6), ui.dp(14))
                },
                LinearLayout.LayoutParams(0, MATCH_PARENT, 1f),
            )
        }
        add("capitals", if (m.capitals) "abc" else "ABC", false) { session.capitals() }
        add("space", t("android.rename.space"), false) { session.type(" ") }
        if (!ui.landscape) {
            into.addView(last, ui.full(2))
            last = ui.row()
        }
        add("erase", t("android.rename.erase"), false) { session.erase() }
        add("save", t(if (m.naming == Naming.NEW_SAVE) "android.name.next" else "android.rename.save"), m.problem == null) { session.rename() }
        into.addView(last, ui.full(2))
    }

    private fun account(into: LinearLayout, m: Model) {
        header(into, t("console.account.title"), t("android.back"))
        columns(into, 0.6f) { left, right ->
            left.addView(ui.body(licence(m), strong = true), ui.full())
            left.addView(ui.body(t("console.account.body")), ui.full(8))
            messages(left, m)
            val link = m.link ?: return@columns
            left.addView(ui.button("browser", t("android.account.open"), main = true) { browse(link) }, ui.full(12))
            right.gravity = Gravity.CENTER_HORIZONTAL
            right.addView(QrView(this, link, ui.dp(220)).apply { contentDescription = t("console.account.title") }, ui.wrap())
        }
    }

    private fun browse(link: String) {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(link)))
        } catch (_: ActivityNotFoundException) {
            session.notice("android.account.no_browser")
        }
    }

    private fun unpair(into: LinearLayout, m: Model) {
        header(into, t("console.unpair.title"), null)
        into.addView(ui.body(t("console.unpair.body")), ui.full(10))
        messages(into, m)
        into.addView(ui.button("cancel", t("android.cancel")) { session.back() }, ui.full(14))
        into.addView(ui.button("confirm", t("console.settings.unpair"), main = m.problem == null) { session.unpair() }, ui.full(6))
    }

    private fun about(into: LinearLayout) {
        header(into, t("android.settings.about"), t("android.back"))
        into.addView(ui.body(t("android.about.version", "version" to "${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})")), ui.full(8))
        into.addView(ui.body(t("android.about.service", "url" to BuildConfig.SERVICE_URL)), ui.full(8))
        into.addView(ui.body(t("legal.no_affiliation")), ui.full(8))
        into.addView(ui.body(t("android.about.fonts"), 17, Colors.MIST), ui.full(8))
    }

    // The countdown of the code, on the monotonic clock.

    private fun tick() {
        updateCountdown()
        clock.postDelayed(::tick, 500)
    }

    private fun updateCountdown() {
        val left = maxOf(0, session.codeDeadline - SystemClock.elapsedRealtime() + 999) / 1000
        countdown?.text = t("console.pairing.expires", "time" to "%d:%02d".format(left / 60, left % 60))
        val percent = session.updatePercent()
        progress?.text = when {
            shown?.screen != Screen.UPDATE -> t("android.scan.reading", "n" to session.readGames())
            percent < 0 -> t("console.loading")
            else -> t("android.update.download", "n" to percent)
        }
    }

    private companion object {
        const val PAIRING = "pairing"
        const val ASKED = "asked"
        const val PICK = 1
        val PLAIN = setOf(Screen.SETTINGS, Screen.UNPAIR, Screen.ABOUT, Screen.EMULATORS, Screen.FOLDER, Screen.GAME, Screen.GATE, Screen.NEW_SAVE, Screen.MISSING, Screen.UPDATE)

        /** The states of a game that say more than the save in place. */
        val LOUD = setOf("conflict", "failed")

        /** "Les jeux d'Alex": the letters that take the apostrophe. */
        const val VOWELS = "aeiouàâäéèêëîïôöùûü"
        val ACCENTS = mapOf("fr" to "ÉÈÊËÀÂÇÎÏÔ", "es" to "ÁÉÍÓÚÜÑ")

        /** The buttons each screen puts the focus on: the first it has. */
        val FIRST = mapOf(
            Screen.WELCOME to listOf("join"), Screen.PAIR to listOf("back"),
            Screen.SETTINGS to listOf("name"),
            Screen.RENAME to listOf("key-65"), Screen.ACCOUNT to listOf("browser"), Screen.UNPAIR to listOf("cancel"), Screen.ABOUT to listOf("back"),
            Screen.EMULATORS to listOf("emulator-melonds", "emulator-retroarch", "emulator-eden"), Screen.FOLDER to listOf("pick"),
            Screen.GATE to listOf("list", "close", "retry", "choose", "here", "back"), Screen.CONFLICT to listOf("take-0"),
            Screen.NEW_SAVE to listOf("zero"), Screen.UPDATE to listOf("allow", "retry", "back"),
            Screen.GAMES to listOf("allow", "show", "done", "again", "stop", "profile-0"),
        )
    }
}
