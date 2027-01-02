package app.syncsave.android

import android.annotation.SuppressLint
import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.drawable.Drawable
import android.util.TypedValue
import android.view.FocusFinder
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Space
import android.widget.TextView
import app.syncsave.core.mobile.Mobile

/** What the shelf takes from the rest of the screens. */
interface Around {
    fun t(key: String, vararg args: Pair<String, Any>): String
    val language: String
    val session: Session

    /** Who plays, and the way to someone else. */
    fun who(m: Model, widest: Int): View
    fun nameOf(m: Model, app: String): String
    fun nameOf(p: Playthrough): String
    fun title(g: Game): String
    fun lastSaved(p: Playthrough): String
    fun overall(m: Model): String
    fun licence(m: Model): String
    fun summary(m: Model, l: Linked): String
}

/** One of two or more choices, side by side: a console, or how the games look.
 *  The one taken stands out. */
@SuppressLint("ViewConstructor")
private class Tab(ui: Ui, text: String, half: Boolean) : TextView(ui.context), Choice {
    init {
        this.text = text
        includeFontPadding = false
        gravity = Gravity.CENTER
        if (half) {
            typeface = Ui.face(context, "alegreya-sans-800")
            setTextSize(TypedValue.COMPLEX_UNIT_PX, 17 * resources.displayMetrics.density)
        } else {
            typeface = Ui.face(context, "jersey-15")
            setTextSize(TypedValue.COMPLEX_UNIT_PX, Ui.GRID * maxOf(1, Math.round(24 * resources.displayMetrics.density / Ui.GRID)))
        }
        minHeight = ui.dp(44)
        setPadding(ui.dp(if (half) 14 else 10), 0, ui.dp(if (half) 14 else 10), 0)
        background = TabFrame(ui, half)
        choosable()
    }

    override fun setSelected(selected: Boolean) {
        super.setSelected(selected)
        setTextColor(if (selected) Colors.SNOW else Colors.MIST)
    }

    override fun getAccessibilityClassName(): CharSequence = "android.widget.Button"

    @SuppressLint("ClickableViewAccessibility")
    override fun onTouchEvent(event: MotionEvent): Boolean {
        // Once the finger leaves it: it may slide along the consoles instead.
        if (event.actionMasked == MotionEvent.ACTION_UP && !isFocused) requestFocusFromTouch()
        return super.onTouchEvent(event)
    }
}

private class TabFrame(private val ui: Ui, private val half: Boolean) : Drawable() {
    private var focused = false
    private var selected = false

    override fun isStateful() = true

    override fun onStateChange(state: IntArray): Boolean {
        focused = android.R.attr.state_focused in state
        selected = android.R.attr.state_selected in state
        invalidateSelf()
        return true
    }

    override fun draw(canvas: Canvas) {
        val u = ui.unit
        if (focused) {
            canvas.stepped(bounds, u, Colors.SNOW)
            canvas.stepped(bounds.inside(2 * u), u, if (selected && half) Colors.SLOT_FOCUS else Colors.DEEP)
        } else if (half && selected) {
            canvas.stepped(bounds.inside(2 * u), u, Colors.SLOT_FOCUS)
        }
        if (!half && selected) {
            val r = bounds
            canvas.save()
            canvas.clipRect(r.left + ui.dp(10), r.bottom - 4 * u, r.right - ui.dp(10), r.bottom - 2 * u)
            canvas.drawColor(if (focused) Colors.SNOW else Colors.RIM)
            canvas.restore()
        }
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** The games of the player on a shelf, then, under it, the game chosen: its
 *  saves and "Play" (ECR-52). It stays from one state to the next: only what
 *  changed is drawn again, so that the shelf never moves under the hand. */
class ShelfScreen(private val ui: Ui, private val around: Around, private val pictures: Pictures) {
    private val session get() = around.session
    val language = around.language

    private val sizes = ShelfSizes(ui)
    private val low = sizes.low

    /** Room for what is said beside the player. */
    private val wide = ui.width >= ui.dp(560)

    /** A part of the screen, and what it was last drawn from. */
    private inner class Part(side: Boolean = true) {
        val view = ui.column().apply { if (side) setPadding(sizes.side, 0, sizes.side, 0) }
        private var from: Any? = null

        fun show(now: Any, build: (LinearLayout) -> Unit): Boolean {
            if (now == from) return false
            from = now
            view.removeAllViews()
            build(view)
            return true
        }
    }

    private val sky = Part()
    private val bar = Part()
    private val panel = Part()
    private val help = Part(side = false)
    private val above = ui.column().apply {
        addView(sky.view)
        addView(bar.view)
    }
    private val row = ShelfRow(ui, sizes, pictures)
    private val content = ui.column().apply {
        setPadding(0, ui.dp(4), 0, ui.dp(8))
        addView(above, ui.full())
        addView(row, ui.full())
        addView(panel.view, ui.full(6))
    }
    private val scroll = ScrollView(ui.context).apply {
        isFillViewport = true
        isFocusable = false
        isVerticalFadingEdgeEnabled = true
        isVerticalScrollBarEnabled = false
        setFadingEdgeLength(ui.dp(8))
        addView(content)
    }
    /** The sizes follow the room there really is, once the bars of Android and the
     *  camera took theirs. */
    val root: LinearLayout = object : LinearLayout(ui.context) {
        override fun onMeasure(widthSpec: Int, heightSpec: Int) {
            if (sizes.fit(MeasureSpec.getSize(heightSpec) - paddingTop - paddingBottom)) row.resize()
            super.onMeasure(widthSpec, heightSpec)
        }
    }.apply {
        orientation = LinearLayout.VERTICAL
        addView(scroll, LinearLayout.LayoutParams(MATCH_PARENT, 0, 1f))
        addView(help.view, ui.full())
        setOnApplyWindowInsetsListener { v, insets ->
            val bars = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout())
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }
    }

    /** The only console shown, null for all of them. */
    private var only: String? = null
    private var model = Model()
    private var games = emptyList<ShelfGame>()
    private var consoles = emptyList<Pair<String, String>>()
    private var shown = emptyList<ShelfGame>()

    /** The game chosen, null for the one that is missing. */
    private var chosen: ShelfGame? = null

    init {
        row.choose = { g -> if (g == null) session.chooseMissing() else session.choose(g.app, g.game) }
        row.press = ::toPanel
        row.describe = ::describe
    }

    private fun t(key: String, vararg args: Pair<String, Any>) = around.t(key, *args)

    private fun describe(g: ShelfGame?): String {
        if (g == null) return t("android.games.missing")
        val n = maxOf(1, g.game.playthroughs.size)
        return listOfNotNull(
            around.title(g.game), g.console, t(g.game.label).takeIf { g.game.label.isNotEmpty() },
            if (n == 1) t("android.saves.one") else t("android.saves.other", "n" to n), t("android.covers.loading").takeIf { g.images.coming },
        ).joinToString(", ")
    }

    fun update(m: Model) {
        model = m
        val all = shelfGames(m.titles, m.images, t("android.shelf.other_console"), m.fetching && m.look == Look.COVERS)
        games = inOrder(all, session.firstOnShelf(all), language)
        consoles = consolesOf(games)
        if (consoles.size < 2 || consoles.none { it.first == only }) only = null
        shown = games.filter { only == null || it.console == only }
        chosen = when {
            m.missing -> null
            else -> shown.find { it.app == m.app && it.game.adapter == m.game?.adapter && it.game.ref == m.game.ref }
                ?: shown.find { m.game == null && it.game.state == "conflict" } ?: shown.firstOrNull()
        }
        // A view that goes must not hand its focus to the next one meanwhile:
        // along the shelf, that would be to choose another game.
        val focused = root.findFocus()
        val inShelf = row.hasFocus()
        root.descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
        showTop(m)
        showBar(m)
        row.show(shown, tallest(games), chosen, m.look, language)
        val asked = question != null
        showPanel(m)
        showHelp(m)
        if (question != null && !asked) atRest()
        root.descendantFocusability = ViewGroup.FOCUS_BEFORE_DESCENDANTS
        if (focused == null) return
        val to = if (inShelf) row.chosen else tagged("${focused.tag}") ?: play() ?: if (m.renaming) first(panel.view, View.FOCUS_DOWN) else row.chosen
        if (to?.isFocused == false) to.requestFocus()
    }

    /** Where the ring goes when the shelf opens: on the game chosen; without a
     *  game, on what brings one. */
    fun start() {
        val first = if (games.isEmpty()) model.folders.firstNotNullOfOrNull { tagged("app-${it.id}") } ?: tagged("find") else null
        (first ?: row.chosen)?.let {
            it.isFocusedByDefault = true
            it.requestFocus()
        }
        if (first == null) {
            scroll.scrollTo(0, 0)
            atRest()
        }
    }

    /** The question just asked, which shows whole even when the ring is on the
     *  shelf. */
    private var question: View? = null

    /** The shelf at the top, or as little lower as the question needs; never
     *  past the games. */
    private fun atRest() {
        scroll.post {
            val to = question?.takeIf { it.isAttachedToWindow }?.let {
                val r = Rect(0, 0, it.width, it.height)
                scroll.offsetDescendantRectToMyCoords(it, r)
                (r.bottom + scroll.verticalFadingEdgeLength - scroll.height).coerceIn(0, maxOf(0, row.top))
            } ?: 0
            if (row.hasFocus()) scroll.scrollTo(0, to)
        }
    }

    /** Back from a screen about the game chosen: on "Play". */
    fun again() {
        start()
        toPanel()
    }

    private fun tagged(tag: String): View? = root.findViewWithTag(tag)

    // Above the shelf.

    /** What an emulator asks of the player. */
    private fun asking(m: Model) = m.folders.filter { l -> l.failure != null || l.profiles.isNotEmpty() || l.games.any { it.status == "confirm" } }

    private fun showTop(m: Model) {
        val state = around.overall(m)
        val said = m.notice?.let { t(it, "games" to m.received) }
        val asks = asking(m).map { it.id to around.summary(m, it) }
        sky.show(listOf(m.player, m.players, if (wide && !low) state to said else null, m.update, asks, if (low) tabs(m) else null)) { into ->
            val line = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
            line.addView(around.who(m, if (low) ui.width / 5 else if (wide) ui.width / 3 else ui.width / 2), ui.wrap())
            val settings = ui.button("settings", t("console.settings.title")) { session.open(Screen.SETTINGS) }
            if (low) {
                line.addView(consoleTabs(), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(8) })
                line.addView(lookTabs(m), ui.wrap().apply { marginStart = ui.dp(8) })
            } else if (wide) {
                line.addView(words(state, said).apply { gravity = Gravity.END }, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginStart = ui.dp(12) })
            } else {
                line.addView(Space(ui.context), LinearLayout.LayoutParams(0, 1, 1f))
            }
            line.addView(settings, ui.wrap().apply { marginStart = ui.dp(12) })
            into.addView(line, ui.full())
            if (m.update.isNotEmpty()) {
                val news = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
                news.addView(ui.body(t("android.update.ready"), 18), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
                news.addView(ui.button("update", t("android.update.start")) { session.update() }, ui.wrap().apply { marginStart = ui.dp(12) })
                into.addView(news, ui.full(6))
            }
            for ((id, text) in asks) into.addView(ui.button("app-$id", text) { session.emulator(id) }, ui.full(6))
        }
    }

    private fun words(state: String, said: String?) =
        ui.short(ui.body(said ?: t(state), 18, if (said == null && state == "console.global.ok") Colors.OK else Colors.MIST, strong = said != null), 3).apply {
            accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
        }

    /** What the tabs are drawn from. */
    private fun tabs(m: Model) = Triple(consoles, only, m.look)

    private fun showBar(m: Model) {
        if (low) return
        val state = around.overall(m)
        val said = m.notice?.let { t(it, "games" to m.received) }
        bar.show(listOf(tabs(m), if (wide) null else state to said)) { into ->
            val line = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
            // Held upright, the consoles have a line of their own.
            line.addView(if (wide) consoleTabs() else words(state, said), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { marginEnd = ui.dp(12) })
            line.addView(lookTabs(m), ui.wrap())
            into.addView(line, ui.full(if (wide) 2 else 6))
            if (!wide && consoles.size > 1) into.addView(consoleTabs(), ui.full(4))
        }
    }

    private fun consoleTabs(): View {
        if (consoles.size < 2) return Space(ui.context)
        val line = ui.row()
        val names = listOf<Pair<String?, String>>(null to t("android.shelf.all")) + consoles
        names.forEachIndexed { i, (name, short) ->
            line.addView(Tab(ui, short, half = false).apply {
                tag = "console-$i"
                isSelected = name == only
                if (name != null) contentDescription = name
                setOnClickListener { see(name) }
            }, ui.wrap())
        }
        return HorizontalScrollView(ui.context).apply {
            isHorizontalScrollBarEnabled = false
            isHorizontalFadingEdgeEnabled = true
            isFocusable = false
            overScrollMode = View.OVER_SCROLL_NEVER
            addView(line)
            addOnLayoutChangeListener(object : View.OnLayoutChangeListener {
                override fun onLayoutChange(v: View, l: Int, t: Int, r: Int, b: Int, ol: Int, ot: Int, or: Int, ob: Int) {
                    // The console shown is among those in sight.
                    v.removeOnLayoutChangeListener(this)
                    val on = line.getChildAt(names.indexOfFirst { it.first == only }) ?: return
                    scrollTo((on.left + on.width / 2 - width / 2).coerceAtLeast(0), 0)
                }
            })
        }
    }

    private fun lookTabs(m: Model): View = ui.row().apply {
        background = Frame(ui, Colors.DEEP, Colors.LINE)
        contentDescription = t("android.shelf.look")
        for (look in Look.entries) addView(Tab(ui, t(nameOf(look)), half = true).apply {
            tag = "look-${look.name.lowercase()}"
            isSelected = m.look == look
            setOnClickListener { session.look(look) }
        }, ui.wrap())
    }

    private fun nameOf(look: Look) = if (look == Look.CARTS) "android.shelf.carts" else "android.shelf.covers"

    private fun see(console: String?) {
        only = console
        if (model.missing) session.unchoose() else update(model)
    }

    /** The console after or before, around; the ring is then on the shelf. */
    private fun turn(step: Int) {
        if (consoles.size < 2) return
        val names = listOf<String?>(null) + consoles.map { it.first }
        see(names[(names.indexOf(only) + step + names.size) % names.size])
        toShelf()
    }

    // Under the shelf.

    private fun play() = tagged("play")

    private fun showPanel(m: Model) {
        val g = chosen
        val here = g != null && m.emulators.any { it.id == g.app && it.installed != null }
        val direct = g != null && here && session.opensGame(g.app, g.game)
        val asks = m.look == Look.COVERS && m.covers?.let { it.available && !it.answered } == true && games.any { it.images.cover.isEmpty() }
        panel.show(listOf(
            g, here, direct, asks, m.covers.takeIf { asks }, m.taken, m.renaming, m.problem, m.busy, m.licence, m.licenceDays, m.licencePaused, m.look,
            m.notice.takeIf { low }, around.overall(m).takeIf { low }, if (g == null) m.folders.map { around.summary(m, it) } else null,
            m.problem != null && session.goesOn(m), around.nameOf(m, g?.app.orEmpty()), games.count { it.game.name == g?.game?.name } > 1, m.removing,
        )) { into ->
            question = null
            if (g == null) missing(into, m) else game(into, m, g, here, direct, asks)
        }
    }

    /** The name of the game and its console, and on their right "Play". */
    private fun head(into: LinearLayout, title: String, under: View?, play: View?) {
        val words = ui.column()
        words.addView(ui.short(ui.title(title, if (low || title.length > 22) 27 else 36), 2))
        if (under != null) words.addView(under, ui.full(3))
        if (play != null && ui.width < ui.dp(480)) {
            into.addView(words, ui.full())
            into.addView(play, ui.full(8))
            return
        }
        val line = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
        line.addView(words, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        if (play != null) line.addView(play, ui.wrap().apply { marginStart = ui.dp(12) })
        into.addView(line, ui.full())
    }

    private fun game(into: LinearLayout, m: Model, g: ShelfGame, here: Boolean, direct: Boolean, asks: Boolean) {
        // A memory card of several games has one place, without a name.
        val saves = g.game.playthroughs.ifEmpty { listOf(Playthrough("", "", active = true, started = true)) }
        val now = saves.find { it.active } ?: saves[0]
        val taken = saves.find { it.id == m.taken && g.game.ref == m.game?.ref && g.app == m.app } ?: now
        val emulator = around.nameOf(m, g.app)
        val under = if (direct && taken !== now) {
            ui.body(t("android.shelf.keeps", "name" to around.nameOf(taken), "current" to around.nameOf(now)), 18, Colors.MIST)
        } else {
            val twice = games.count { it.game.name == g.game.name } > 1
            val state = t(g.game.label).takeIf { g.game.label.isNotEmpty() && g.game.state != "up_to_date" }
            ui.body(listOfNotNull(g.console, emulator.takeIf { twice }, state).joinToString(" · "), 18, if (g.game.state == "failed") Colors.ERROR else Colors.MIST)
        }
        val open = t(if (direct) "android.saves.play" else "android.open.list", "name" to emulator)
        val button = if (!here || m.renaming) null else ui.button("play", open, main = true) {
            on(g) { if (g.game.title.isEmpty()) session.play(g.app) else session.play(taken, around.nameOf(taken)) }
        }.apply {
            gravity = Gravity.CENTER
            contentDescription = listOf(open, around.nameOf(taken)).joinToString(", ")
            if (direct) {
                setTextSize(TypedValue.COMPLEX_UNIT_PX, Ui.GRID * Math.round((if (low) 27 else 36) * resources.displayMetrics.density / Ui.GRID))
                minWidth = ui.dp(150)
            } else maxWidth = ui.width / 2
        }
        head(into, around.title(g.game), under, button)

        // Said before the press: the emulator shows its list, not this game.
        if (here && !direct && !m.renaming) into.addView(ui.body(t("android.open.before", "name" to emulator, "game" to around.title(g.game)), 18), ui.full(6))
        if (!here) into.addView(ui.body(t("android.linked.gone", "name" to emulator), 18), ui.full(6))
        // What waits for the player comes right under the name.
        if (g.game.state == "conflict") into.addView(ui.button("choose", t("android.conflict.choose")) { on(g) { session.decide(g.app, g.game) } }, ui.full(6))
        told(into, m)
        if (g.game.state in LOUD && g.game.why.isNotEmpty()) into.addView(ui.body(t(g.game.why), 18), ui.full(6))
        if (asks) question(into, m)
        if (m.renaming) into.addView(ui.title(t("android.saves.which"), 27), ui.full(8))

        val cards = saves.map { p -> card(m, g, p, p === taken && !m.renaming, saves.size > 1) }.toMutableList<View>()
        val named = g.game.title.isNotEmpty()
        if (named && !m.renaming && saves.size < Mobile.MaxPlaythroughs) cards += fresh(g)
        grid(into, cards)
        if (m.renaming) return
        if (saves.size >= Mobile.MaxPlaythroughs) into.addView(ui.body(t("android.library.too_many_playthroughs"), 18, Colors.MIST), ui.full(8))
        val more = mutableListOf<View>()
        if (named) more += ui.button("rename", t("android.saves.rename")) { on(g) { if (saves.size == 1) session.name(saves[0]) else session.renaming(true) } }
        if (g.images.source.isNotEmpty() && m.look == Look.COVERS) {
            more += ui.button("uncover", t(if (m.removing) "android.covers.remove_yes" else "android.covers.remove")) {
                on(g) { if (m.removing) session.removeCover(g.game) else session.removing() }
            }
        }
        foot(into, m, more)
        if (m.removing) into.addView(ui.body(t("android.covers.remove_body"), 18, Colors.MIST), ui.full(6))
    }

    /** What went wrong, and what goes on; on a low screen, all that is said. */
    private fun told(into: LinearLayout, m: Model) {
        m.problem?.let {
            val line = ui.panel(Colors.ERROR, ui.row().apply { gravity = Gravity.CENTER_VERTICAL })
            // Where SyncSave tries again by itself, it says so.
            line.addView(ui.body(t(if (session.goesOn(m)) "android.offline.waiting" else it), 18), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            line.accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
            into.addView(line, ui.full(8))
            into.addView(ui.button("retry", t("android.retry")) { session.retry() }, ui.full(6))
        }
        if (low && m.notice != null) into.addView(ui.body(t(m.notice, "games" to m.received), 18, strong = true), ui.full(6))
        if (m.licencePaused) into.addView(ui.body(around.licence(m), 18), ui.full(6))
        if (m.busy) into.addView(ui.body(t("console.loading"), 18, Colors.MIST), ui.full(6))
    }

    /** Asked once, under "Play", which stays where it is: both answers are the
     *  same button, and nothing waits for them (AD-27). */
    private fun question(into: LinearLayout, m: Model) {
        val said = ui.column()
        said.addView(ui.title(t("android.covers.ask"), 27))
        said.addView(ui.body(t("android.covers.ask_body", "source" to m.covers?.source.orEmpty()), 17, Colors.MIST), ui.full(4))
        val answer = { key: String, text: String, yes: Boolean ->
            ui.button(key, text) { session.allowCovers(yes) }.apply {
                gravity = Gravity.CENTER
                minWidth = ui.dp(76)
            }
        }
        val answers = listOf(answer("covers-yes", t("android.covers.yes"), true), answer("covers-no", t("android.covers.no"), false))
        val box = ui.panel(Colors.RIM, if (wide) ui.row().apply { gravity = Gravity.CENTER_VERTICAL } else ui.column())
        if (wide) {
            box.addView(said, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            for (v in answers) box.addView(v, ui.wrap().apply { marginStart = ui.dp(8) })
        } else {
            val line = ui.row()
            answers.forEachIndexed { i, v -> line.addView(v, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { if (i > 0) marginStart = ui.dp(8) }) }
            box.addView(said, ui.full())
            box.addView(line, ui.full(6))
        }
        into.addView(box, ui.full(6))
        question = box
    }

    /** A save: the one the game opens has the yellow of the save, the one just
     *  taken a light edge. Taking one changes nothing before "Play". */
    private fun card(m: Model, g: ShelfGame, p: Playthrough, taken: Boolean, several: Boolean): View {
        val now = p.active
        return RowButton(ui, if (now) Colors.SAVE else if (taken) Colors.SNOW else Colors.LINE, if (now || taken) Colors.SLOT else Colors.BOARD).apply {
            setPadding(ui.dp(13), ui.dp(9), ui.dp(13), ui.dp(9))
            tag = "save-${p.id}"
            isSelected = taken
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_VERTICAL
            val line = ui.row().apply { gravity = Gravity.CENTER_VERTICAL }
            if (now) line.addView(ui.art("save", ui.dp(20), ui.dp(20)), ui.wrap().apply { marginEnd = ui.dp(8) })
            line.addView(ui.short(ui.title(around.nameOf(p), 20, if (now) Colors.SAVE else Colors.SNOW), 2), LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            addView(line, ui.full())
            // What was just played may not have left yet.
            val begun = p.started || p.id == g.game.holds && g.game.label != "android.state.empty"
            val last = if (begun) around.lastSaved(p) else t("android.saves.not_started")
            if (last.isNotEmpty()) addView(ui.short(ui.body(last, 17, Colors.MIST), 2), ui.full(3))
            contentDescription = listOfNotNull(
                if (m.renaming) t("android.saves.rename") else null, around.nameOf(p), t("android.saves.active").takeIf { now && several }, last.ifEmpty { null },
            ).joinToString(", ")
            setOnClickListener {
                on(g) { if (m.renaming) session.name(p) else session.take(p) }
                if (!m.renaming) toPanel()
            }
        }
    }

    private fun fresh(g: ShelfGame): View = RowButton(ui, fill = Colors.DEEP).apply {
        tag = "add"
        gravity = Gravity.CENTER
        contentDescription = t("android.saves.new")
        addView(ui.title("+", 27, Colors.RIM), ui.wrap())
        addView(ui.title(t("android.saves.new_short"), 20, Colors.MIST), ui.wrap().apply { marginStart = ui.dp(10) })
        setOnClickListener { on(g) { session.newSave() } }
    }

    /** Cards of one size, as many side by side as the screen holds. */
    private fun grid(into: LinearLayout, cards: List<View>) {
        val gap = ui.dp(8)
        val each = maxOf(1, (ui.width - 2 * sizes.side + gap) / (ui.dp(160) + gap))
        for (line in cards.chunked(each)) {
            val row = ui.row()
            for (i in 0 until each) {
                row.addView(line.getOrNull(i) ?: Space(ui.context), LinearLayout.LayoutParams(0, MATCH_PARENT, 1f).apply { if (i > 0) marginStart = gap })
                line.getOrNull(i)?.minimumHeight = ui.dp(60)
            }
            into.addView(row, ui.full(6))
        }
    }

    /** What is needed less often, then the licence. */
    private fun foot(into: LinearLayout, m: Model, more: List<View>) {
        val buttons = more + ui.button("sync", t("console.home.sync_now")) { session.syncNow() }
        val room = ui.width - 2 * sizes.side
        var line: LinearLayout? = null
        var used = 0
        for (b in buttons) {
            b.measure(0, 0)
            if (line == null || used + b.measuredWidth > room) {
                line = ui.row().also { into.addView(it, ui.full(10)) }
                used = 0
            }
            line.addView(b, ui.wrap().apply { if (used > 0) marginStart = ui.dp(8) })
            used += b.measuredWidth + ui.dp(8)
        }
        if (low) into.addView(ui.body(t(around.overall(m)), 17, Colors.MIST), ui.full(8))
        if (!m.licencePaused) into.addView(ui.body(around.licence(m), 17, Colors.MIST), ui.full(if (low) 2 else 8))
    }

    /** At the end of the plank, the outline of a game that does not show: its
     *  emulator, known or not. */
    private fun missing(into: LinearLayout, m: Model) {
        head(into, t("android.games.missing"), null, null)
        told(into, m)
        into.addView(ui.body(t("android.games.missing_body")), ui.full(6))
        val above = asking(m)
        for (l in m.folders) if (l !in above) into.addView(ui.button("app-${l.id}", around.summary(m, l)) { session.emulator(l.id) }, ui.full(8))
        into.addView(ui.button("find", t("android.home.add")) { session.emulators() }, ui.full(8))
        foot(into, m, emptyList())
    }

    private fun showHelp(m: Model) {
        val other = if (m.look == Look.CARTS) Look.COVERS else Look.CARTS
        val many = consoles.size > 1
        help.show(listOf(other, many)) { into ->
            val wide = ui.width >= ui.dp(480)
            val line = listOfNotNull(
                t("console.help.confirm", "button" to "A"), t("console.help.back", "button" to "B"),
                t("android.shelf.help_look", "button" to "Y", "look" to t(nameOf(other))),
                t("android.shelf.help_consoles", "button" to "L R").takeIf { many && wide },
            )
            into.addView(ui.body(line.joinToString(if (wide) "      " else "   "), 17, Colors.MIST).apply {
                gravity = Gravity.END
                setPadding(ui.dp(20), ui.dp(2), ui.dp(20), ui.dp(4))
            }, ui.full())
        }
    }

    /** Does something about a game: it is the one chosen, even when the player
     *  did not choose it. */
    private fun on(g: ShelfGame, act: () -> Unit) {
        session.hold(g.app, g.game)
        act()
    }

    // The gamepad.

    private fun toShelf() {
        row.chosen?.requestFocus()
        atRest()
    }

    /** From the game chosen on to "Play". */
    private fun toPanel() {
        chosen?.let { session.hold(it.app, it.game) }
        (play() ?: first(panel.view, View.FOCUS_DOWN))?.requestFocus()
    }

    private fun first(part: ViewGroup, direction: Int) = part.getFocusables(direction).firstOrNull { it is Choice }

    /** "Back" goes up: from the saves to the shelf; false on the shelf itself. */
    fun back(): Boolean {
        if (model.renaming) {
            session.renaming(false)
            return true
        }
        if (row.hasFocus() || games.isEmpty()) return false
        toShelf()
        return true
    }

    /** The cross and the stick go by where things are on the screen; the focus
     *  only enters the shelf on the game chosen. */
    private fun move(direction: Int) {
        val at = root.findFocus() ?: return start()
        val sideways = direction == View.FOCUS_LEFT || direction == View.FOCUS_RIGHT
        if (row.hasFocus()) {
            when (direction) {
                View.FOCUS_LEFT -> row.move(-1)
                View.FOCUS_RIGHT -> row.move(1)
                View.FOCUS_DOWN -> toPanel()
                else -> (tagged("console-${consoles.indexOfFirst { it.first == only } + 1}") ?: tagged("look-${model.look.name.lowercase()}"))?.requestFocus()
            }
            return
        }
        val inside = if (above.hasFocus()) above else panel.view
        var to = FocusFinder.getInstance().findNextFocus(inside, at, direction)
        if (sideways) to = at.level(to, direction)
        when {
            to != null && to !== at -> to.requestFocus(direction)
            sideways -> {}
            inside === above && direction == View.FOCUS_DOWN || inside !== above && direction == View.FOCUS_UP -> toShelf()
            inside !== above -> scroll.smoothScrollBy(0, ui.dp(80))
        }
    }

    /** Whether the shelf took this key. */
    fun key(e: KeyEvent): Boolean {
        val direction = when (e.keyCode) {
            KeyEvent.KEYCODE_DPAD_LEFT -> View.FOCUS_LEFT
            KeyEvent.KEYCODE_DPAD_RIGHT -> View.FOCUS_RIGHT
            KeyEvent.KEYCODE_DPAD_UP -> View.FOCUS_UP
            KeyEvent.KEYCODE_DPAD_DOWN -> View.FOCUS_DOWN
            else -> null
        }
        val down = e.action == KeyEvent.ACTION_DOWN
        when {
            direction != null -> if (down) move(direction)
            e.keyCode in BEFORE -> if (down && e.repeatCount == 0) turn(-1)
            e.keyCode in AFTER -> if (down && e.repeatCount == 0) turn(1)
            // The upper button, whatever the layout of the gamepad.
            e.keyCode == KeyEvent.KEYCODE_BUTTON_Y || e.keyCode == KeyEvent.KEYCODE_BUTTON_X ->
                if (down && e.repeatCount == 0) session.look(if (model.look == Look.CARTS) Look.COVERS else Look.CARTS)
            else -> return false
        }
        return true
    }

    private companion object {
        /** The states of a game that say more than the save in place. */
        val LOUD = setOf("conflict", "failed")
        val BEFORE = setOf(KeyEvent.KEYCODE_BUTTON_L1, KeyEvent.KEYCODE_BUTTON_L2, KeyEvent.KEYCODE_PAGE_UP)
        val AFTER = setOf(KeyEvent.KEYCODE_BUTTON_R1, KeyEvent.KEYCODE_BUTTON_R2, KeyEvent.KEYCODE_PAGE_DOWN)
    }
}
