package app.syncsave.android

import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.graphics.Canvas
import android.graphics.ColorFilter
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.Shader
import android.graphics.drawable.Drawable
import android.os.SystemClock
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.ViewTreeObserver
import android.widget.HorizontalScrollView
import kotlin.math.max
import kotlin.math.min

/** The sizes of the shelf on this screen, in its pixels: one pixel of the
 *  drawings on the shelf, and one of the game chosen. Both are whole, so that
 *  every pixel stays a square (DESIGN.md). */
class ShelfSizes(ui: Ui) {
    private val dp = ui.dp(10) / 10f
    private val tall = ui.free / dp
    private val wide = ui.width / dp
    private val upright = !ui.landscape

    /** A screen as low as the one of a small console: one line above the shelf. */
    val low = ui.landscape && tall < 440

    private fun pixel(size: Float) = max(1, (size * dp).toInt())

    var big = 1
        private set
    var small = 1
        private set

    /** The game chosen takes what the rest leaves of a height, so that its first
     *  saves show whole, their date included; true when the sizes changed. */
    fun fit(height: Int): Boolean {
        val tall = height / dp
        val now = pixel(when {
            low -> ((tall - 238) / TALLEST).coerceIn(2.5f, 3f)
            // Held upright: more than one game in sight.
            upright -> if (wide >= 600) 6f else 4f
            else -> ((tall - AROUND) / TALLEST).coerceIn(2.5f, if (wide >= 800) 6f else 4.5f)
        })
        if (now == big) return false
        big = now
        small = min(pixel(if (low) 2f else 3f), max(1, big * 3 / 4))
        return true
    }

    init {
        fit(ui.free)
    }

    val side = ui.dp(20)
    val gap = ui.dp(if (wide < 760) 20 else 26)
    val between = ui.dp(28)
    val above = ui.dp(6)
    val plank = Ui.bitmap(ui.context, "plank").height * pixel(if (low) 1f else 1.5f)

    private companion object {
        /** The tallest drawing of carts.png. */
        const val TALLEST = 50

        /** What stands above and under the games: the two bars, the plank, the
         *  name of the game, a row of saves with a date on two lines, the help. */
        const val AROUND = 319
    }
}

/** The plank is the ground of the row: it stays while the games go by. */
private class Ground(private val ui: Ui, private val sizes: ShelfSizes) : Drawable() {
    private val plank = Ui.bitmap(ui.context, "plank")
    private val paint = Paint().apply { isFilterBitmap = false }
    private val night = Paint()

    override fun onBoundsChange(b: Rect) {
        night.shader = LinearGradient(0f, b.top.toFloat(), 0f, b.bottom.toFloat(), Colors.BOARD and 0xFFFFFF, Colors.BOARD, Shader.TileMode.CLAMP)
    }

    override fun draw(canvas: Canvas) {
        canvas.drawRect(bounds, night)
        val width = plank.width * sizes.plank / plank.height
        for (x in bounds.left until bounds.right step width) {
            canvas.drawBitmap(plank, null, Rect(x, bounds.bottom - sizes.plank, x + width, bounds.bottom), paint)
        }
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** The games side by side on the plank, the one chosen in large, and after the
 *  last one the outline of a game that is missing. The focus only ever goes to
 *  the game chosen; the cross, the stick and the finger choose another one. */
@SuppressLint("ViewConstructor")
class ShelfRow(private val ui: Ui, private val sizes: ShelfSizes, private val pictures: Pictures) : HorizontalScrollView(ui.context) {
    /** The player chose a game, null for the one that is missing; then pressed
     *  the one chosen already. */
    var choose: (ShelfGame?) -> Unit = {}
    var press: () -> Unit = {}

    private val strip = Strip()
    private var carts = emptyList<CartView>()
    private var tall = 47
    private val ring = CartView.ring(ui)

    /** The game chosen stays in the middle, until a finger moves the shelf. */
    private var centred = true
    private var glide = false

    /** Until when the shelf glides towards it, on the clock of uptimeMillis. */
    private var glides = 0L
    private val keep = ViewTreeObserver.OnPreDrawListener {
        centre()
        true
    }

    private fun centre() {
        if (!centred || isLayoutRequested || SystemClock.uptimeMillis() < glides) return
        val v = chosen ?: return
        val to = (v.left + v.width / 2 - width / 2).coerceIn(0, max(0, strip.width - width))
        if (to == scrollX) return
        if (glide) {
            glides = SystemClock.uptimeMillis() + GLIDE
            smoothScrollTo(to, 0)
        } else scrollTo(to, 0)
        glide = false
    }

    @SuppressLint("ClickableViewAccessibility")
    override fun onTouchEvent(event: MotionEvent): Boolean {
        if (event.actionMasked == MotionEvent.ACTION_MOVE) centred = false
        return super.onTouchEvent(event)
    }

    val chosen: CartView? get() = carts.find { it.chosen }

    init {
        isFillViewport = true
        isFocusable = false
        isHorizontalScrollBarEnabled = false
        overScrollMode = OVER_SCROLL_NEVER
        background = Ground(ui, sizes)
        addView(strip)
    }

    /** Shows games, and the one chosen among them; null is the missing one. A
     *  game that did not change keeps its view and its place. */
    fun show(games: List<ShelfGame>, tallest: Int, chosen: ShelfGame?, look: Look, language: String) {
        val wanted: List<ShelfGame?> = games + null
        val old = carts
        val same = old.size == wanted.size && old.indices.all { i -> old[i].game.let { if (it == null) wanted[i] == null else it.same(wanted[i]) } }
        val turned = old.firstOrNull()?.look != look
        val known = if (same) emptyMap() else old.associateBy { it.game?.let { g -> Triple(g.app, g.game.adapter, g.id) } }
        carts = wanted.mapIndexed { i, g ->
            val before = if (same) old[i] else known[g?.let { Triple(it.app, it.game.adapter, it.id) }]
            if (before != null && before.game == g && (before.look == look || g == null)) before
            else CartView(ui, pictures, g, look, language).also { v ->
                if (before != null && before.look == look) v.takes(before)
                v.contentDescription = describe(g)
                v.arrived = ::arrived
                v.setOnFocusChangeListener { _, has -> if (has && !v.chosen) pick(v) }
                v.setOnClickListener { press() }
            }
        }
        if (same) {
            carts.forEachIndexed { i, v ->
                if (v === old[i]) return@forEachIndexed
                old[i].near(false)
                strip.removeViewAt(i)
                strip.addView(v, i)
            }
        } else {
            old.filter { it !in carts }.forEach { it.near(false) }
            strip.removeAllViews()
            carts.forEach(strip::addView)
        }
        if (tall != tallest) {
            tall = tallest
            strip.requestLayout()
        }
        val now = carts.first { it.game?.same(chosen) ?: (chosen == null) }
        // A picture that comes moves nothing: the finger may be further along.
        val stays = old.find { it.chosen }?.let { was -> was.game?.same(chosen) ?: (chosen == null) } == true
        mark(now)
        if (!stays || !same || turned) centred = true
    }

    var describe: (ShelfGame?) -> String = { "" }

    /** The sizes changed. */
    fun resize() {
        chosen?.let(::mark)
        strip.requestLayout()
    }

    private fun mark(v: CartView) {
        for (c in carts) {
            c.chosen = c === v
            c.scale = if (c === v && c.game != null) sizes.big else sizes.small
        }
    }

    /** The player takes a game in hand: it grows from the plank, once, and the
     *  shelf brings it to the middle. */
    private fun pick(v: CartView) {
        mark(v)
        centred = true
        // An arrow that is held leaves the shelf no time to glide.
        val moves = ValueAnimator.areAnimatorsEnabled()
        glide = moves && SystemClock.uptimeMillis() >= glides
        if (!glide) glides = 0
        if (moves) {
            v.lift = 0.67f
            v.postDelayed({ v.lift = 0.83f }, 60)
            v.postDelayed({ v.lift = 1f }, 120)
        }
        if (!v.isFocused) v.requestFocus()
        choose(v.game)
    }

    /** Goes along the shelf; false at its end. */
    fun move(step: Int): Boolean {
        val to = carts.getOrNull(carts.indexOfFirst { it.chosen } + step) ?: return false
        pick(to)
        playSoundEffect(android.view.SoundEffectConstants.getContantForFocusDirection(if (step > 0) View.FOCUS_RIGHT else View.FOCUS_LEFT))
        return true
    }

    /** A cover out of sight takes the room it needs; in sight, it makes do with
     *  the one it has. */
    private fun arrived(v: CartView) {
        if (v.left > scrollX + width) v.settle()
    }

    override fun addFocusables(views: ArrayList<View>, direction: Int, mode: Int) {
        chosen?.let { if (it.visibility == VISIBLE) views += it }
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        super.onLayout(changed, l, t, r, b)
        centre()
        sight()
    }

    override fun onScrollChanged(l: Int, t: Int, oldl: Int, oldt: Int) {
        super.onScrollChanged(l, t, oldl, oldt)
        sight()
    }

    override fun onDetachedFromWindow() {
        viewTreeObserver.removeOnPreDrawListener(keep)
        super.onDetachedFromWindow()
        carts.forEach { it.near(false) }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        centred = true
        viewTreeObserver.addOnPreDrawListener(keep)
    }

    private var from = 0
    private var to = 0

    /** Only what is near the screen is drawn, and has its picture. */
    private fun sight() {
        if (width == 0) return
        from = scrollX - width
        to = scrollX + 2 * width
        for (v in carts) v.near(v.right > from && v.left < to)
        strip.invalidate()
    }

    private companion object {
        /** A little more than HorizontalScrollView takes to glide. */
        const val GLIDE = 300L
    }

    private inner class Strip : ViewGroup(ui.context) {
        init {
            setWillNotDraw(false)
            clipChildren = false
        }

        private val line = Paint().apply { color = Colors.LINE }

        /** Where the lines between two consoles go. */
        private val lines = mutableListOf<Int>()

        private fun far(i: Int): Boolean {
            val (a, b) = carts[i - 1].game to carts[i].game
            return a != null && b != null && a.console != b.console
        }

        override fun onMeasure(widthSpec: Int, heightSpec: Int) {
            var width = 2 * (sizes.side - ring)
            carts.forEachIndexed { i, v ->
                v.measure(0, 0)
                width += v.measuredWidth + if (i == 0) 0 else sizes.gap - 2 * ring + if (far(i)) sizes.between else 0
            }
            setMeasuredDimension(max(width, MeasureSpec.getSize(widthSpec)), sizes.above + tall * sizes.big + sizes.plank)
        }

        override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
            lines.clear()
            var x = sizes.side - ring
            val bottom = height - sizes.plank + ring
            carts.forEachIndexed { i, v ->
                if (i > 0) x += sizes.gap - 2 * ring
                if (i > 0 && far(i)) {
                    lines += x + ring + (sizes.between - sizes.gap) / 2
                    x += sizes.between
                }
                v.layout(x, bottom - v.measuredHeight, x + v.measuredWidth, bottom)
                x += v.measuredWidth
            }
        }

        override fun onDraw(canvas: Canvas) {
            val ground = height - sizes.plank
            for (x in lines) if (x in from..to) canvas.drawRect(
                x.toFloat(), (ground - 44 * sizes.small).toFloat(), (x + ui.unit).toFloat(), (ground - 4 * sizes.small).toFloat(), line,
            )
        }

        override fun drawChild(canvas: Canvas, child: View, time: Long) =
            if (child.right > from && child.left < to) super.drawChild(canvas, child, time) else false
    }
}
