package app.syncsave.android

import android.annotation.SuppressLint
import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.Paint
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.TextView
import app.syncsave.core.mobile.QR
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/** The colours of the site (DESIGN.md, "Site"): ember is an action, yellow
 *  is the save. */
object Colors {
    val DEEP = Color.parseColor("#08131d")
    val BOARD = Color.parseColor("#0e2130")
    val SLOT = Color.parseColor("#142c3c")
    val SLOT_FOCUS = Color.parseColor("#1f4152")
    val RIM = Color.parseColor("#4c7f86")
    val SNOW = Color.parseColor("#fff6da")
    val MIST = Color.parseColor("#b7c6c4")
    val INK = Color.parseColor("#1a0d12")
    val EMBER = Color.parseColor("#f0532d")
    val EMBER_LIP = Color.parseColor("#a32d17")
    val EMBER_RIM = Color.parseColor("#3d0f0b")
    val SAVE = Color.parseColor("#ffcf4d")
    val ERROR = Color.parseColor("#ffa695")
    val LINE = Color.parseColor("#274552")
    val OK = Color.parseColor("#8fdba0")
}

/** Sizes, faces and small views of the screens. */
class Ui(val context: Context) {
    private val metrics = context.resources.displayMetrics
    val landscape = context.resources.configuration.orientation == Configuration.ORIENTATION_LANDSCAPE

    /** One pixel of the frames. */
    val unit = max(1, dp(2f))

    fun dp(value: Float) = (value * metrics.density).roundToInt()
    fun dp(value: Int) = dp(value.toFloat())

    val width: Int get() = metrics.widthPixels
    val height: Int get() = metrics.heightPixels

    /** The height that the bars of Android and the camera leave. */
    val free: Int = context.getSystemService(WindowManager::class.java).currentWindowMetrics.let { m ->
        val bars = m.windowInsets.getInsets(WindowInsets.Type.navigationBars() or WindowInsets.Type.displayCutout())
        m.bounds.height() - bars.top - bars.bottom
    }

    /** Pixel face: its grid counts 27 pixels to the em, so a size is a
     *  multiple of 13.5 px. */
    fun title(text: CharSequence, sizeDp: Int, color: Int = Colors.SNOW) = TextView(context).apply {
        this.text = text
        typeface = face(context, "jersey-15")
        includeFontPadding = false
        val wanted = sizeDp * metrics.density * min(context.resources.configuration.fontScale, MAX_SCALE)
        setTextSize(TypedValue.COMPLEX_UNIT_PX, max(1, (wanted / GRID).roundToInt()) * GRID)
        setTextColor(color)
    }

    /** What is read: never under 17. */
    fun body(text: CharSequence, sizeDp: Int = 19, color: Int = Colors.SNOW, strong: Boolean = false) = TextView(context).apply {
        this.text = text
        typeface = face(context, if (strong) "alegreya-sans-800" else "alegreya-sans-500")
        setTextSize(
            TypedValue.COMPLEX_UNIT_PX,
            sizeDp * metrics.density * min(context.resources.configuration.fontScale, MAX_SCALE),
        )
        setLineSpacing(0f, 1.05f)
        setTextColor(color)
    }

    /** The face of what is read, for a name too long in pixels. */
    fun narrow(view: TextView) {
        view.typeface = face(context, "alegreya-sans-800")
        view.setTextSize(TypedValue.COMPLEX_UNIT_PX, 19 * metrics.density * min(context.resources.configuration.fontScale, MAX_SCALE))
    }

    /** A name as long as the player made it: cut on the screen, whole for a
     *  screen reader. */
    fun <T : TextView> short(view: T, lines: Int = 1): T = view.apply {
        maxLines = lines
        ellipsize = TextUtils.TruncateAt.END
        contentDescription = text
    }

    fun column() = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }

    /** Never aligned on the baselines: a text pushed down would be cut. */
    fun row() = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        isBaselineAligned = false
    }

    fun full(top: Int = 0) = LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(top) }
    fun wrap(top: Int = 0) = LinearLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT).apply { topMargin = dp(top) }

    fun panel(border: Int = Colors.SLOT, content: LinearLayout = column(), fill: Int = Colors.BOARD) = content.apply {
        background = Frame(this@Ui, fill, border)
        val p = dp(12)
        setPadding(p, p, p, p)
    }

    fun button(key: String, text: String, main: Boolean = false, action: () -> Unit) = PixelButton(this, main).apply {
        tag = key
        this.text = text
        setOnClickListener { action() }
    }

    /** A drawing of the site, each of its pixels a whole number of ours. */
    fun art(name: String, maxWidth: Int, maxHeight: Int, description: String? = null) = Art(context, bitmap(context, name), maxWidth, maxHeight).apply {
        contentDescription = description
        importantForAccessibility =
            if (description == null) View.IMPORTANT_FOR_ACCESSIBILITY_NO else View.IMPORTANT_FOR_ACCESSIBILITY_YES
    }

    companion object {
        const val GRID = 13.5f
        const val MAX_SCALE = 1.3f
        private val faces = HashMap<String, Typeface>()
        private val bitmaps = HashMap<String, Bitmap>()

        fun face(context: Context, name: String): Typeface =
            faces.getOrPut(name) { Typeface.createFromAsset(context.assets, "fonts/$name.ttf") }

        fun bitmap(context: Context, name: String): Bitmap = bitmaps.getOrPut(name) {
            context.assets.open("$name.png").use { requireNotNull(BitmapFactory.decodeStream(it)) }
        }
    }
}

private val solid = Paint().apply { isAntiAlias = false }

/** Fills a rectangle whose corners go in two steps. */
internal fun Canvas.stepped(r: Rect, u: Int, color: Int) {
    solid.color = color
    drawRect(r.left + 2f * u, r.top.toFloat(), r.right - 2f * u, r.bottom.toFloat(), solid)
    drawRect(r.left + 1f * u, r.top + 1f * u, r.right - 1f * u, r.bottom - 1f * u, solid)
    drawRect(r.left.toFloat(), r.top + 2f * u, r.right.toFloat(), r.bottom - 2f * u, solid)
}

internal fun Rect.inside(by: Int) = Rect(left + by, top + by, right - by, bottom - by)

/** A frame of the site. */
open class Frame(protected val ui: Ui, protected val fill: Int, protected val rim: Int) : Drawable() {
    override fun draw(canvas: Canvas) {
        canvas.stepped(bounds, ui.unit, rim)
        canvas.stepped(bounds.inside(ui.unit), ui.unit, fill)
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** The frame of a button: a lip it loses when pressed, and the ring of the
 *  focus, 4 dp wide. */
private class ButtonFrame(private val ui: Ui, private val main: Boolean) : Drawable() {
    private var focused = false
    private var pressed = false

    override fun isStateful() = true

    override fun onStateChange(state: IntArray): Boolean {
        val f = android.R.attr.state_focused in state
        val p = android.R.attr.state_pressed in state
        if (f == focused && p == pressed) return false
        focused = f
        pressed = p
        invalidateSelf()
        return true
    }

    override fun draw(canvas: Canvas) {
        val u = ui.unit
        if (focused) canvas.stepped(bounds, u, Colors.SNOW)
        val r = bounds.inside(2 * u)
        canvas.stepped(r, u, if (main) Colors.EMBER_RIM else Colors.RIM)
        val body = r.inside(u)
        if (main && !pressed) {
            canvas.stepped(body, u, Colors.EMBER_LIP)
            body.bottom -= 2 * u
        }
        canvas.stepped(body, u, if (main) Colors.EMBER else if (focused) Colors.SLOT_FOCUS else Colors.SLOT)
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** What the ring of the focus goes to. */
interface Choice

/** Focused first, a view takes the click of the same touch. */
internal fun View.focusOnTouch(event: MotionEvent) {
    if (event.actionMasked == MotionEvent.ACTION_DOWN && !isFocused) requestFocusFromTouch()
}

/** Left and right stay on the line: Android would go up to the bar of the
 *  screen from a row that has nothing beside it. Two columns are one line. */
internal fun View.level(to: View?, direction: Int): View? {
    if (to == null || direction != View.FOCUS_LEFT && direction != View.FOCUS_RIGHT) return to
    val top = { v: View -> IntArray(2).also(v::getLocationInWindow)[1] }
    if (top(to) < top(this) + height && top(this) < top(to) + to.height) return to
    val columns = generateSequence(parent) { it.parent }.firstOrNull { it is Columns } ?: return this
    return if (generateSequence(to.parent) { it.parent }.any { it === columns }) to else this
}

/** Two columns side by side, from one to the other whatever the height. */
class Columns(context: Context) : LinearLayout(context) {
    init {
        isBaselineAligned = false
    }
}

internal fun View.choosable() {
    isClickable = true
    isFocusable = true
    isFocusableInTouchMode = true
    defaultFocusHighlightEnabled = false
    isSoundEffectsEnabled = true
}

/** A button for the finger and the gamepad: it keeps the focus in touch
 *  mode, so that the ring always shows where a press of A goes. */
@SuppressLint("ViewConstructor")
class PixelButton(ui: Ui, main: Boolean) : TextView(ui.context), Choice {
    init {
        typeface = Ui.face(context, "jersey-15")
        includeFontPadding = false
        setTextSize(TypedValue.COMPLEX_UNIT_PX, max(1, (24 * resources.displayMetrics.density / Ui.GRID).roundToInt()) * Ui.GRID)
        setTextColor(if (main) Colors.INK else Colors.SNOW)
        gravity = Gravity.CENTER_VERTICAL
        background = ButtonFrame(ui, main)
        val side = ui.dp(16)
        setPadding(side, ui.dp(12), side, ui.dp(14))
        minHeight = ui.dp(52)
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

/** A drawing in pixels, never smoothed. */
@SuppressLint("ViewConstructor")
class Art(context: Context, private val bitmap: Bitmap, private val maxWidth: Int, private val maxHeight: Int) : View(context) {
    private val paint = Paint().apply {
        isFilterBitmap = false
        isAntiAlias = false
    }

    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val room = if (MeasureSpec.getMode(widthSpec) == MeasureSpec.UNSPECIFIED) maxWidth else min(maxWidth, MeasureSpec.getSize(widthSpec))
        val scale = max(1, min(room / bitmap.width, maxHeight / bitmap.height))
        setMeasuredDimension(bitmap.width * scale, bitmap.height * scale)
    }

    override fun onDraw(canvas: Canvas) = canvas.drawBitmap(bitmap, null, Rect(0, 0, width, height), paint)
}

/** A QR code, its quiet zone of 4 modules included. */
@SuppressLint("ViewConstructor")
class QrView(context: Context, text: String, private val side: Int) : View(context) {
    private val code = QR(text)
    private val modules = code.size().toInt() + 8
    private var module = 1

    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val room = if (MeasureSpec.getMode(widthSpec) == MeasureSpec.UNSPECIFIED) side else min(side, MeasureSpec.getSize(widthSpec))
        module = max(1, room / modules)
        setMeasuredDimension(modules * module, modules * module)
    }

    override fun onDraw(canvas: Canvas) {
        canvas.drawColor(Color.WHITE)
        solid.color = Color.BLACK
        for (y in 0 until modules - 8) for (x in 0 until modules - 8) {
            if (!code.dark(x.toLong(), y.toLong())) continue
            val left = (x + 4f) * module
            val top = (y + 4f) * module
            canvas.drawRect(left, top, left + module, top + module, solid)
        }
    }
}

/** The night of the site: a plain sky, its stars at the top. */
class Night(private val ui: Ui) : Drawable() {
    private val stars = Ui.bitmap(ui.context, "stars")
    private val paint = Paint().apply { isFilterBitmap = false }

    override fun draw(canvas: Canvas) {
        canvas.drawColor(Colors.DEEP)
        val scale = max(1, ui.dp(2))
        var x = bounds.left
        while (x < bounds.right) {
            canvas.drawBitmap(stars, null, Rect(x, 0, x + stars.width * scale, stars.height * scale), paint)
            x += stars.width * scale
        }
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(filter: ColorFilter?) {}

    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.OPAQUE
}
