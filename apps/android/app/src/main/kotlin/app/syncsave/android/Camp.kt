package app.syncsave.android

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.drawable.Drawable
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.LinearLayout
import android.widget.TextView
import kotlin.math.ceil
import kotlin.math.max
import kotlin.math.min

/** A row to press, and what it holds. */
@SuppressLint("ViewConstructor")
class RowButton(ui: Ui, rim: Int = Colors.LINE, fill: Int = Colors.BOARD) : LinearLayout(ui.context), Choice {
    init {
        orientation = HORIZONTAL
        isBaselineAligned = false
        gravity = Gravity.CENTER_VERTICAL
        background = ChoiceFrame(ui, rim, fill, Colors.SLOT_FOCUS)
        setPadding(ui.dp(14), ui.dp(10), ui.dp(14), ui.dp(10))
        choosable()
    }

    override fun focusSearch(direction: Int): View? = level(super.focusSearch(direction), direction)

    override fun getAccessibilityClassName(): CharSequence = "android.widget.Button"

    @SuppressLint("ClickableViewAccessibility")
    override fun onTouchEvent(event: MotionEvent): Boolean {
        focusOnTouch(event)
        return super.onTouchEvent(event)
    }
}

/** A frame of the site, and around it the ring of the focus. */
class ChoiceFrame(private val ui: Ui, private val rim: Int, private val fill: Int, private val focusedFill: Int, private val focusedRim: Int = rim) : Drawable() {
    private var focused = false

    override fun isStateful() = true

    override fun onStateChange(state: IntArray): Boolean {
        val f = android.R.attr.state_focused in state
        if (f == focused) return false
        focused = f
        invalidateSelf()
        return true
    }

    override fun draw(canvas: Canvas) {
        val u = ui.unit
        if (focused) canvas.stepped(bounds, u, Colors.SNOW)
        val r = bounds.inside(2 * u)
        canvas.stepped(r, u, if (focused) focusedRim else rim)
        canvas.stepped(r.inside(u), u, if (focused) focusedFill else fill)
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

private val crisp = Paint().apply {
    isFilterBitmap = false
    isAntiAlias = false
}

/** The travellers of the site: one cape by player, in the order of the
 *  account, then the outline of the next one. */
object Travellers {
    const val WIDTH = 16
    const val HEIGHT = 18
    private const val CAPES = 8
    private val cut = HashMap<Int, Bitmap>()

    /** rank is null for the one who is not there yet. */
    fun of(context: Context, rank: Int?): Bitmap {
        val i = if (rank == null) CAPES else rank % CAPES
        return cut.getOrPut(i) { Bitmap.createBitmap(Ui.bitmap(context, "players"), i * WIDTH, 0, WIDTH, HEIGHT) }
    }
}

/** A drawing whose pixels are as large as the camp says. */
@SuppressLint("ViewConstructor")
private class Sprite(context: Context, val bitmap: Bitmap) : View(context) {
    var scale = 1

    init {
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
    }

    override fun onMeasure(widthSpec: Int, heightSpec: Int) = setMeasuredDimension(bitmap.width * scale, bitmap.height * scale)
    override fun onDraw(canvas: Canvas) = canvas.drawBitmap(bitmap, null, Rect(0, 0, width, height), crisp)
}

/** A player of the camp: the traveller, and the name under it. */
@SuppressLint("ViewConstructor")
class PersonButton(private val ui: Ui, rank: Int?, name: String) : LinearLayout(ui.context), Choice {
    private val sprite = Sprite(ui.context, Travellers.of(ui.context, rank))
    private val label: TextView = ui.short(ui.title(name, 27), 2)
    private val under = ui.dp(4)

    init {
        orientation = VERTICAL
        gravity = Gravity.CENTER_HORIZONTAL
        label.gravity = Gravity.CENTER_HORIZONTAL
        label.background = ChoiceFrame(ui, Colors.RIM, Colors.SLOT, Colors.EMBER, Colors.EMBER_RIM)
        label.setPadding(ui.dp(14), ui.dp(10), ui.dp(14), ui.dp(12))
        // The name carries the ring of the whole.
        label.isDuplicateParentStateEnabled = true
        addView(sprite)
        addView(label, LayoutParams(WRAP_CONTENT, WRAP_CONTENT).apply { topMargin = under })
        contentDescription = name
        choosable()
    }

    override fun onFocusChanged(gained: Boolean, direction: Int, previous: Rect?) {
        super.onFocusChanged(gained, direction, previous)
        label.setTextColor(if (gained) Colors.INK else Colors.SNOW)
    }

    private fun measureLabel(width: Int) =
        label.measure(MeasureSpec.makeMeasureSpec(width, MeasureSpec.AT_MOST), MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED))

    /** A word of the name is cut in two. */
    private fun broken(): Boolean {
        val l = label.layout
        return (0 until l.lineCount - 1).map(l::getLineEnd).any { label.text[it - 1].isLetterOrDigit() && label.text[it].isLetterOrDigit() }
    }

    /** What stands under the feet in a place of this width. */
    fun below(width: Int): Int {
        label.maxWidth = width
        measureLabel(width)
        if (broken()) {
            // A long word: narrower letters, then a single line.
            ui.narrow(label)
            label.setPadding(ui.dp(9), label.paddingTop, ui.dp(9), label.paddingBottom)
            measureLabel(width)
            if (broken()) label.maxLines = 1
            measureLabel(width)
        }
        // A name on two lines is no wider than its longest one.
        val l = label.layout
        if (l.lineCount > 1) {
            label.maxWidth = (0 until l.lineCount).maxOf { ceil(l.getLineWidth(it)).toInt() } + label.paddingLeft + label.paddingRight + 1
            measureLabel(width)
        }
        return label.measuredHeight + under
    }

    fun size(width: Int, scale: Int) {
        sprite.scale = scale
        sprite.forceLayout()
        label.forceLayout()
        forceLayout()
        measure(MeasureSpec.makeMeasureSpec(width, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED))
    }

    override fun focusSearch(direction: Int): View? = level(super.focusSearch(direction), direction)

    override fun getAccessibilityClassName(): CharSequence = "android.widget.Button"

    @SuppressLint("ClickableViewAccessibility")
    override fun onTouchEvent(event: MotionEvent): Boolean {
        focusOnTouch(event)
        return super.onTouchEvent(event)
    }
}

/** The players around the fire, in as many rows as they need. */
@SuppressLint("ViewConstructor")
class Camp(private val ui: Ui, people: List<PersonButton>, private val placed: (feet: Int, scale: Int) -> Unit) : ViewGroup(ui.context) {
    private val fire = Sprite(ui.context, Ui.bitmap(ui.context, "camp/fire"))
    private val glow = Ui.bitmap(ui.context, "camp/glow")
    private val scene = Ui.bitmap(ui.context, "camp/scene")

    /** The players, and null where the fire is: in the middle of the first row. */
    private var rows = emptyList<List<View>>()
    private val feet = mutableListOf<Int>()
    private var below = emptyList<Int>()
    private var place = 0
    private var scale = 1

    init {
        people.forEach(::addView)
        addView(fire)
        setWillNotDraw(false)
        clipChildren = false
    }

    private fun arrange(width: Int) {
        val people = (0 until childCount).map(::getChildAt).filter { it !== fire }
        val perRow = max(2, width / ui.dp(96))
        val count = people.size + 1
        val lines = (count + perRow - 1) / perRow
        val sizes = (0 until lines).map { count / lines + if (it < count % lines) 1 else 0 }
        val all = people.toMutableList<View>().apply { add(sizes[0] / 2, fire) }
        var from = 0
        rows = sizes.map { n -> all.subList(from, from + n).toList().also { from += n } }
        place = min(width / sizes[0], ui.dp(180))
        below = rows.map { row -> row.maxOf { (it as? PersonButton)?.below(place - ui.dp(4)) ?: 0 } }
    }

    private fun tall(scale: Int) = rows.size * (Travellers.HEIGHT * scale + ui.dp(8)) + below.sum() + ui.dp(4)

    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val width = MeasureSpec.getSize(widthSpec)
        arrange(width)
        val least = max(3, ui.dp(58) / Travellers.HEIGHT)
        val most = max(least, min(ui.dp(96) / Travellers.HEIGHT, place * 9 / 10 / Travellers.WIDTH))
        val room = if (MeasureSpec.getMode(heightSpec) == MeasureSpec.EXACTLY) MeasureSpec.getSize(heightSpec) else tall(least)
        scale = (most downTo least).firstOrNull { tall(it) <= room } ?: least
        for (row in rows) for (v in row) {
            if (v is PersonButton) v.size(place - ui.dp(4), scale)
            else {
                fire.scale = scale
                fire.forceLayout()
                fire.measure(0, 0)
            }
        }
        setMeasuredDimension(width, max(room, tall(scale)))
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        feet.clear()
        var y = height - ui.dp(4)
        for (i in rows.indices.reversed()) {
            val ground = y - below[i]
            feet.add(0, ground)
            var x = (width - rows[i].size * place) / 2
            for (v in rows[i]) {
                val left = x + (place - v.measuredWidth) / 2
                val top = ground - if (v === fire) fire.measuredHeight - scale else Travellers.HEIGHT * scale
                v.layout(left, top, left + v.measuredWidth, top + v.measuredHeight)
                x += place
            }
            y = ground - Travellers.HEIGHT * scale - ui.dp(8)
        }
        again()
    }

    /** Says again where the feet are: what holds the camp may have moved. */
    fun again() {
        feet.firstOrNull()?.let { placed(it, scale) }
    }

    override fun onDraw(canvas: Canvas) {
        // The ground of the rows under the first one, which is the one of the
        // scene behind.
        val from = (scene.width - width / scale - 1) / 2
        for (ground in feet.drop(1)) {
            val src = Rect(max(0, from), Scene.FEET - 2, min(scene.width, from + width / scale + 1), Scene.FEET + 5)
            canvas.drawBitmap(scene, src, Rect(0, ground - 2 * scale, src.width() * scale, ground + 5 * scale), crisp)
        }
        val x = fire.left + fire.width / 2 - glow.width * scale / 2
        val y = fire.bottom - fire.height / 2 - glow.height * scale / 2
        canvas.drawBitmap(glow, null, Rect(x, y, x + glow.width * scale, y + glow.height * scale), crisp)
    }
}

/** The camp at night behind the players: its ground is under their feet. */
class Scene(private val ui: Ui) : Drawable() {
    private val scene = Ui.bitmap(ui.context, "camp/scene")
    private val plain = Paint()
    private var feet = 0
    private var scale = 0

    fun stand(at: Int, by: Int) {
        if (at == feet && by == scale) return
        feet = at
        scale = by
        invalidateSelf()
    }

    override fun draw(canvas: Canvas) {
        canvas.drawColor(SKY)
        if (scale == 0) return
        plain.color = SOIL
        canvas.drawRect(0f, feet.toFloat(), bounds.right.toFloat(), bounds.bottom.toFloat(), plain)
        val left = (bounds.width() - scene.width * scale) / 2
        val top = feet - FEET * scale
        canvas.drawBitmap(scene, null, Rect(left, top, left + scene.width * scale, top + scene.height * scale), crisp)
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.OPAQUE

    companion object {
        /** The row of the picture right under the feet (art/draw.py). */
        const val FEET = 291
        private val SKY = Color.parseColor("#0a1826")
        private val SOIL = Color.parseColor("#07131d")
    }
}
