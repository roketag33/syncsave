package app.syncsave.android

import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LightingColorFilter
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Rect
import android.graphics.RectF
import android.os.SystemClock
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import android.text.TextUtils
import android.view.View
import java.util.Locale
import kotlin.math.max
import kotlin.math.min

/** A game on the shelf: with a cover, its box, in the proportions of the cover;
 *  else what its console reads, and behind its window the small picture of the
 *  game, or a label drawn for it (DESIGN.md, "Troisième audace"). Without a
 *  game, the outline of one that is missing. It draws everything itself: three
 *  hundred of them stay light. */
@SuppressLint("ViewConstructor")
class CartView(private val ui: Ui, private val pictures: Pictures, val game: ShelfGame?, val look: Look, language: String) : View(ui.context), Choice {
    private val support = SHAPES.getValue(game?.shape ?: "none")
    private val name = game?.game?.name.orEmpty()
    private val locale = Locale.forLanguageTag(language)
    private val id: String
    private val cover: Boolean
    private val label = labelOf(game?.id.orEmpty())
    private val come = ::came

    init {
        val (picture, isCover) = game?.picture(look) ?: ("" to false)
        id = picture
        cover = isCover && !pictures.failed(picture)
        choosable()
        // The shelf goes to the game chosen itself.
        revealOnFocusHint = false
        tag = game?.let { "title-${it.index}" } ?: "missing"
    }

    /** A cover known from the start has its box at once; one that comes while the
     *  player looks takes the place of the cartridge once it is there. */
    var boxed = cover
        private set

    /** Its place on the shelf, in pixels of the drawing: a cover that comes fits
     *  in it, so that no game in sight moves. */
    var place = if (cover) boxOf(pictures.ratio(id) ?: game!!.box).w else support.w
        private set

    /** One pixel of the drawing. */
    var scale = 1
        set(value) {
            if (field == value) return
            field = value
            words = null
            requestLayout()
            invalidate()
        }

    /** In hand, as large as it grows from the plank: from 0 to 1. */
    var lift = 1f
        set(value) {
            if (field == value) return
            field = value
            invalidate()
        }

    var chosen = false
        set(value) {
            if (field == value) return
            field = value
            words = null
            isSelected = value
            invalidate()
        }

    /** What is not up to date, at its corner; the words are under the shelf. */
    private val mark = game?.let { Mark.of(it.game) }

    /** Its picture came: the shelf may give it another place. */
    var arrived: (CartView) -> Unit = {}

    private var near = false
    private var bitmap: Bitmap? = null
    private var words: StaticLayout? = null
    private val ring = ring(ui)

    /** Its picture is being read: the window stays dark, where the label of a
     *  game without one would only flash. */
    private val reading get() = id.isNotEmpty() && bitmap == null && !pictures.failed(id)

    /** Its cover is on its way, from its site, then from the disk. */
    private val waits get() = look == Look.COVERS && (game?.images?.coming == true || cover && !boxed && reading)
    private val beat = Runnable { invalidate() }

    /** For the tests. */
    internal val pictured get() = bitmap != null

    /** The cover of another moment of the same game takes the place this one had. */
    fun takes(old: CartView) {
        if (!cover || old.id == id) return
        place = old.place
        boxed = old.boxed
    }

    /** Near the screen, a game has its picture; further, it lets it go. */
    fun near(on: Boolean) {
        if (near == on) return
        near = on
        if (id.isEmpty()) return
        if (on) {
            bitmap = pictures.get(id, come)
            if (bitmap != null) shown()
        } else {
            pictures.leave(id, come)
            bitmap = null
        }
    }

    private fun came() {
        if (!near) return
        bitmap = pictures.get(id, come)
        shown()
        invalidate()
    }

    private fun shown() {
        if (bitmap == null) {
            if (pictures.failed(id)) boxed = false
            words = null
            return
        }
        if (cover && !boxed) {
            boxed = true
            requestLayout()
        }
        arrived(this)
    }

    /** Out of sight, the place follows the box; true when it changed. */
    fun settle(): Boolean {
        val wanted = if (!boxed) place else boxOf(pictures.ratio(id) ?: return false).w
        if (wanted == place) return false
        place = wanted
        requestLayout()
        return true
    }

    private val drawn: Shape
        get() = if (boxed) boxOf(pictures.ratio(id) ?: game!!.box, place) else support

    override fun onMeasure(widthSpec: Int, heightSpec: Int) =
        setMeasuredDimension(place * scale + 2 * ring, drawn.h * scale + 2 * ring)

    override fun getAccessibilityClassName(): CharSequence = "android.widget.Button"

    override fun drawableStateChanged() {
        super.drawableStateChanged()
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val s = drawn
        val u = scale
        canvas.save()
        canvas.translate(ring + (place - s.w) * u / 2f, (height - ring - s.h * u).toFloat())
        if (isFocused) focus(canvas, s.w * u, s.h * u)
        if (lift < 1f) canvas.scale(lift, lift, s.w * u / 2f, (s.h * u).toFloat())
        val filter = if (chosen || isPressed) null else DIM
        art.colorFilter = filter
        smooth.colorFilter = filter
        val picture = bitmap
        if (s.at != SHAPES.getValue("none").at) {
            window(canvas, s, u) {
                when {
                    picture != null -> picture(canvas, s, u, picture)
                    reading -> canvas.drawColor(DARK)
                    else -> label(canvas, s, u)
                }
            }
            if (picture == null && !reading && !s.round) name(canvas, s, u)
            if (waits) window(canvas, s, u) { canvas.drawColor(VEIL) }
        }
        if (boxed) edges(canvas, s, u) else canvas.drawBitmap(
            Ui.bitmap(context, "carts"), Rect(s.at * WIDEST, CELL - s.h, s.at * WIDEST + s.w, CELL), Rect(0, 0, s.w * u, s.h * u), art,
        )
        // The strip of paper is stuck on the disc.
        if (picture == null && !reading && s.round) name(canvas, s, u)
        if (waits) loader(canvas, s, u)
        mark?.draw(canvas, ui, s.w * u)
        canvas.restore()
    }

    /** Eight squares in a ring, two pixels of the drawing each, that light up in
     *  turn, as on a PC; still when the player turned the animations off. Nothing
     *  is drawn again once the cover is there, or out of sight. */
    private fun loader(canvas: Canvas, s: Shape, u: Int) {
        val left = (s.x + s.lw / 2f - 4) * u
        val top = (s.y + s.lh / 2f - 4) * u
        if (s.round) {
            plain.color = DARK
            canvas.drawRect(left - 2 * u, top - 2 * u, left + 10 * u, top + 10 * u, plain)
        }
        val moves = ValueAnimator.areAnimatorsEnabled()
        val now = SystemClock.uptimeMillis()
        val turn = (now / BEAT % RING.size).toInt()
        RING.forEachIndexed { i, (x, y) ->
            val light = if (moves) GLOW[min((turn - i).mod(RING.size), GLOW.size - 1)] else STILL
            plain.color = Colors.SNOW and 0xFFFFFF or (light shl 24)
            val l = left + 3 * x * u
            val t = top + 3 * y * u
            canvas.drawRect(l, t, l + 2 * u, t + 2 * u, plain)
        }
        if (!moves) return
        removeCallbacks(beat)
        postDelayed(beat, BEAT - now % BEAT)
    }

    private fun focus(canvas: Canvas, w: Int, h: Int) {
        plain.color = Colors.SNOW
        val at = ring.toFloat()
        val thick = ui.dp(3).toFloat()
        canvas.drawRect(-at, -at, w + at, -at + thick, plain)
        canvas.drawRect(-at, h + at - thick, w + at, h + at, plain)
        canvas.drawRect(-at, -at, -at + thick, h + at, plain)
        canvas.drawRect(w + at - thick, -at, w + at, h + at, plain)
    }

    /** What shows through the window of the drawing. */
    private inline fun window(canvas: Canvas, s: Shape, u: Int, draw: () -> Unit) {
        canvas.save()
        if (s.round) {
            path.rewind()
            path.addCircle((s.x + s.lw / 2f) * u, (s.y + s.lh / 2f) * u, s.lw * u / 2f, Path.Direction.CW)
            canvas.clipPath(path)
        } else {
            canvas.clipRect(s.x * u, s.y * u, (s.x + s.lw) * u, (s.y + s.lh) * u)
        }
        draw()
        canvas.restore()
    }

    /** The middle of the foot of the label drawn for this game. */
    private fun label(canvas: Canvas, s: Shape, u: Int) {
        canvas.drawColor(DARK)
        val (colour, view) = label
        val left = s.x * u - (LABEL - s.lw) * u / 2
        val top = (s.y + s.lh - LABEL) * u
        canvas.drawBitmap(
            Ui.bitmap(context, "labels"), Rect(colour * LABEL, view * LABEL, (colour + 1) * LABEL, (view + 1) * LABEL),
            Rect(left, top, left + LABEL * u, top + LABEL * u), art,
        )
    }

    private fun picture(canvas: Canvas, s: Shape, u: Int, b: Bitmap) {
        canvas.drawColor(DARK)
        val w = s.lw * u.toFloat()
        val h = s.lh * u.toFloat()
        // Whole when filling the label would cut more than a quarter of it.
        val cut = b.width.toFloat() / b.height / (w / h)
        val whole = !cover && !s.round && min(cut, 1 / cut) < 0.75f
        val by = if (whole) min(w / b.width, h / b.height) else max(w / b.width, h / b.height)
        val left = s.x * u + (w - b.width * by) / 2
        val top = s.y * u + (h - b.height * by) / 2
        // Pixels grow as squares; a larger picture shrinks smoothly.
        val fine = cover || b.width > 200 || b.width > 64 && !chosen
        canvas.drawBitmap(b, null, RectF(left, top, left + b.width * by, top + b.height * by), if (fine) smooth else art)
    }

    /** The name, written by the screen: whole under the shelf. */
    private fun name(canvas: Canvas, s: Shape, u: Int) {
        if (name.isEmpty()) return
        val ink = if (s.round) Colors.INK else Colors.SNOW
        val text = words ?: write(s, u).also { words = it }
        text.paint.color = if (chosen) ink else dim(ink)
        val leading = text.paint.textSize * LINE - (text.paint.fontMetrics.descent - text.paint.fontMetrics.ascent)
        canvas.save()
        if (s.round) {
            // On a strip of paper, under the hub.
            val top = (s.h - 5 - PAPER) * u
            plain.color = if (chosen) Colors.SNOW else dim(Colors.SNOW)
            canvas.drawRect(2f * u, top.toFloat(), (s.w - 2f) * u, top + PAPER * u.toFloat(), plain)
            canvas.clipRect(2 * u, top, (s.w - 2) * u, top + PAPER * u)
            canvas.translate(2f * u, top + (PAPER * u - text.lineCount * text.paint.textSize * LINE) / 2 + leading / 2)
        } else {
            canvas.clipRect(s.x * u, s.y * u, (s.x + s.lw) * u, (s.y + s.lh) * u)
            canvas.translate((s.x + 1f) * u, (s.y + 1f) * u + leading / 2)
        }
        text.draw(canvas)
        canvas.restore()
    }

    private fun write(s: Shape, u: Int): StaticLayout {
        val big = chosen && fitsBig(name, s)
        val paint = TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
            typeface = Ui.face(context, if (big) "jersey-15" else "alegreya-sans-800")
            textLocale = locale
            textSize = when {
                // The pixel face by whole steps, as large as fitsBig counted.
                big -> Ui.GRID * max(1, min(u / 2, (27 * resources.displayMetrics.density / Ui.GRID).toInt()))
                chosen -> 4f * u
                else -> letterOf(name, s).toFloat() * u
            }
            if (!s.round) setShadowLayer(0.1f, 0f, max(1, ui.dp(1)).toFloat(), SHADE)
        }
        val width = (if (s.round) s.w - 4 else s.lw - 2) * u
        val line = paint.textSize * LINE
        val lines = if (s.round) min(3, (PAPER * u / line).toInt()) else ((s.lh - 1) * u / line).toInt()
        val own = paint.fontMetricsInt.let { it.descent - it.ascent }
        return StaticLayout.Builder.obtain(name, 0, name.length, paint, width)
            .setAlignment(Layout.Alignment.ALIGN_CENTER)
            .setIncludePad(false)
            .setLineSpacing(line - own, 1f)
            .setHyphenationFrequency(if (big) Layout.HYPHENATION_FREQUENCY_NONE else Layout.HYPHENATION_FREQUENCY_NORMAL)
            .setMaxLines(max(1, lines))
            .setEllipsize(TextUtils.TruncateAt.END)
            .build()
    }

    /** A box around a cover: the light from above and from the left, as on the
     *  cartridges, a spine, and a pixel cut at each corner. */
    private fun edges(canvas: Canvas, s: Shape, u: Int) {
        val w = s.w * u.toFloat()
        val h = s.h * u.toFloat()
        val one = u.toFloat()
        val line = { color: Int, l: Float, t: Float, r: Float, b: Float ->
            plain.color = if (chosen) color else dim(color)
            canvas.drawRect(l, t, r, b, plain)
        }
        line(LIGHT, one, 0f, w - one, one)
        line(SHADOW, one, h - one, w - one, h)
        line(LIGHT, 0f, one, one, h - one)
        line(SPINE, one, one, 2 * one, h - one)
        line(DARK, 2 * one, one, 3 * one, h - one)
        line(SHADOW, w - one, one, w, h - one)
    }

    companion object {
        /** The height of a cell of carts.png, the side of one of labels.png, and
         *  the height of the strip of paper of a disc. */
        private const val CELL = 50
        private const val LABEL = 48
        private const val PAPER = 14
        private const val LINE = 1f

        private val DARK = Color.parseColor("#11161d")
        private val VEIL = Color.parseColor("#c711161d")

        /** The ring of the wait, from its first corner; how long each square
         *  leads, and the light of the last ones, then of the others. */
        private val RING = listOf(0 to 0, 1 to 0, 2 to 0, 2 to 1, 2 to 2, 1 to 2, 0 to 2, 0 to 1)
        private const val BEAT = 120L
        private val GLOW = intArrayOf(0xFF, 0xA6, 0x66, 0x33)
        private const val STILL = 0x73
        private val LIGHT = Color.parseColor("#5d6878")
        private val SPINE = Color.parseColor("#3a434f")
        private val SHADOW = Color.parseColor("#2b323d")
        private val SHADE = Color.parseColor("#99000000")

        /** The games that are not in hand stay a little in the dark. */
        private const val REST = 0xE0
        private val DIM = LightingColorFilter(Color.rgb(REST, REST, REST), 0)
        private fun dim(c: Int) = Color.rgb(Color.red(c) * REST / 255, Color.green(c) * REST / 255, Color.blue(c) * REST / 255)

        private val art = Paint().apply {
            isFilterBitmap = false
            isAntiAlias = false
        }
        private val smooth = Paint(Paint.FILTER_BITMAP_FLAG)
        private val plain = Paint().apply { isAntiAlias = false }
        private val path = Path()

        /** The room around a game for the ring of the focus. */
        fun ring(ui: Ui) = ui.dp(6)
    }
}

/** The small mark of a game that is not up to date. */
private class Mark(private val color: Int, private val rows: List<String>) {
    fun draw(canvas: Canvas, ui: Ui, right: Int) {
        val u = ui.unit
        val side = 9 * u
        val left = right - side + 2 * u
        val top = -2 * u
        canvas.stepped(Rect(left, top, left + side, top + side), u, color)
        canvas.stepped(Rect(left + u, top + u, left + side - u, top + side - u), u, Colors.DEEP)
        paint.color = color
        rows.forEachIndexed { y, row ->
            row.forEachIndexed { x, c ->
                if (c == '#') canvas.drawRect((left + (x + 2) * u).toFloat(), (top + (y + 2) * u).toFloat(), (left + (x + 3) * u).toFloat(), (top + (y + 3) * u).toFloat(), paint)
            }
        }
    }

    companion object {
        private val paint = Paint().apply { isAntiAlias = false }
        private val WARN = listOf("  #  ", "  #  ", "  #  ", "     ", "  #  ")
        private val UP = listOf("  #  ", " ### ", "# # #", "  #  ", "  #  ")
        private val DOWN = listOf("  #  ", "  #  ", "# # #", " ### ", "  #  ")
        private val MOVES = Color.parseColor("#9fd3e0")
        private val DECIDE = Color.parseColor("#f2b84b")

        fun of(g: Game): Mark? = when (g.state) {
            "failed" -> Mark(Colors.ERROR, WARN)
            "conflict" -> Mark(DECIDE, WARN)
            "local_changes", "upload_pending" -> Mark(MOVES, UP)
            "behind" -> Mark(MOVES, DOWN)
            else -> null
        }
    }
}
