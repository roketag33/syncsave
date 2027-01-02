package app.syncsave.android

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Shader
import android.graphics.Typeface
import android.net.Uri
import java.io.ByteArrayOutputStream
import kotlin.math.abs

/** Invented games for the shelf, with invented pictures: none is the one of a
 *  real game. */
object ShelfGames {
    private val firsts = listOf(
        "La montagne", "Royaume", "Jardin", "Les sapins", "L'île", "Le phare", "Château", "Rivière", "Soleil", "Le vieux pont", "Forêt", "Orage", "Comète", "La caverne", "Un hiver",
        "Lanterne", "Moulin", "Le désert", "Étoile", "Caravane",
    )
    private val seconds = listOf(
        "de lune", "de minuit", "sans fin", "de cristal", "des brumes", "du matin", "oublié", "d'argent", "couchant", "perdu", "sous la neige", "des géants", "en feu", "du nord", "aux mille portes",
    )
    private val systems = listOf("nds", "gb", "gba", "gc", "switch", "snes", "n64", "psp", "psx", "n3ds", "wii", "md", "nes", "ps2", "psvita")
    private const val HOUR = 3_600_000L

    val emulator = Emulator("melonds", "melonDS", "", "", "me.magnum.melonds", emptyList(), emptyList(), emptyList(), Start(Uri.EMPTY), Start(Uri.EMPTY), true)

    /** Its games do not open by themselves. */
    val other = emulator.copy(id = "snes9x-ex", name = "Snes9x EX+")

    fun save(i: Int, name: String, ago: Long, started: Boolean = true) = Playthrough(
        if (i == 0) "main" else "save$i", name, i == 0, started, if (started) System.currentTimeMillis() - ago * HOUR else 0, if (i % 2 == 0) "Retroid" else "PC du salon", i % 2 == 0,
    )

    val three = listOf(save(0, "Sans mourir", 20), save(1, "100 %", 240), save(2, "Avec les enfants", 0, started = false))

    fun game(i: Int, system: String, name: String, saves: List<Playthrough>, state: String = "up_to_date") = Game(
        system, "%08X".format(i * 7919 + 13), name, "known", "", emptyMap(), "$system/%08X/f/main".format(i * 7919 + 13), emptyList(), state,
        when (state) {
            "conflict" -> "android.state.conflict"
            "failed" -> "android.state.failed"
            "local_changes" -> "android.state.to_send"
            "behind" -> "android.state.to_receive"
            else -> "android.state.ok"
        },
        when (state) {
            "conflict" -> "android.why.conflict"
            "failed" -> "android.why.read"
            else -> "android.why.ok"
        },
        adapter = system, title = "%08X".format(i * 7919 + 13), playthroughs = saves, holds = "main", opens = true,
    )

    /** n games: a few consoles for a few of them, more for many. */
    fun some(n: Int): List<Game> = List(n) { i ->
        val consoles = when {
            n <= 6 -> 3
            n <= 40 -> 7
            else -> systems.size
        }
        game(i, systems[if (i == 0) 0 else (i * 5 + i / 7) % consoles], "${firsts[i % firsts.size]} ${seconds[(i + i / firsts.size) % seconds.size]}", if (i == 0) three else listOf(save(0, "", 30L + i)))
    }

    /** The pictures of games: every one a cover, or an icon, or what cover and
     *  icon say by its rank. */
    fun images(games: List<Game>, cover: (Int) -> Boolean, icon: (Int) -> Boolean) = games.mapIndexed { i, g ->
        val box = CONSOLES.getValue(g.system).box
        val (system, title) = idOf(g)
        "$system/$title" to Images(if (cover(i)) "cover|$i|$box|${g.name}" else "", if (icon(i)) "icon|$i" else "")
    }.toMap()

    fun model(games: List<Game>, look: Look = Look.CARTS, images: Map<String, Images> = emptyMap()) = Model(
        screen = Screen.HOME, linked = true, licence = "android.licence.trial_other", licenceDays = 12, emulators = listOf(emulator, other), app = "melonds",
        folders = listOf(Linked("melonds", true, games = games)), players = listOf(Player("main", "Léo"), Player("p1", "Zoé", 1)), player = "main", look = look, images = images,
    )

    /** What an id of images draws, as a PNG. */
    fun draw(id: String): ByteArray {
        val parts = id.split('|')
        val seed = parts[1].toInt()
        val bitmap = if (parts[0] == "icon") icon(seed) else cover(seed, parts[2].toFloat(), parts[3])
        return ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    }

    private fun colour(seed: Int, s: Float, v: Float) = Color.HSVToColor(floatArrayOf((seed * 67 % 360).toFloat(), s, v))

    private fun icon(seed: Int) = Bitmap.createBitmap(32, 32, Bitmap.Config.ARGB_8888).apply {
        for (y in 0 until 32) for (x in 0 until 32) {
            val hill = 22 - abs((x + seed * 5) % 16 - 8)
            val sun = (x - 9) * (x - 9) + (y - 8) * (y - 8) < 18
            setPixel(x, y, if (y > hill) colour(seed, 0.7f, 0.18f) else if (sun) Color.rgb(226, 214, 190) else colour(seed, 0.7f, 0.3f + y / 64f))
        }
    }

    private fun cover(seed: Int, ratio: Float, name: String): Bitmap {
        val h = if (ratio > 1) (512 / ratio).toInt() else 512
        val w = (h * ratio).toInt()
        val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val c = Canvas(b)
        val p = Paint(Paint.ANTI_ALIAS_FLAG)
        p.shader = LinearGradient(0f, 0f, 0f, h.toFloat(), colour(seed, 0.75f, 0.35f), colour(seed + 2, 0.55f, 0.95f), Shader.TileMode.CLAMP)
        c.drawRect(0f, 0f, w.toFloat(), h.toFloat(), p)
        p.shader = null
        p.color = Color.argb(200, 255, 244, 214)
        c.drawCircle(w * (0.3f + seed % 5 * 0.1f), h * 0.5f, h * 0.1f, p)
        for (k in 0..2) {
            p.color = colour(seed + k, 0.6f, 0.45f - k * 0.14f)
            val hills = Path()
            hills.moveTo(0f, h.toFloat())
            for (x in 0..w step 4) hills.lineTo(x.toFloat(), h * (0.66f + k * 0.11f) + h * 0.05f * kotlin.math.sin(x * 6.0 / w + seed + k * 2).toFloat())
            hills.lineTo(w.toFloat(), h.toFloat())
            c.drawPath(hills, p)
        }
        p.typeface = Typeface.create(Typeface.SERIF, Typeface.BOLD)
        p.textAlign = Paint.Align.CENTER
        val words = name.uppercase().split(' ')
        val lines = words.chunked(if (words.size > 3) 2 else 1).map { it.joinToString(" ") }
        p.textSize = h * 0.1f
        p.textSize *= minOf(1f, w * 0.9f / lines.maxOf(p::measureText))
        lines.forEachIndexed { i, line ->
            val y = h * 0.16f + i * p.textSize * 1.1f
            p.style = Paint.Style.STROKE
            p.strokeWidth = p.textSize / 6
            p.color = Color.BLACK
            c.drawText(line, w / 2f, y, p)
            p.style = Paint.Style.FILL
            p.color = Color.WHITE
            c.drawText(line, w / 2f, y, p)
        }
        return b
    }
}
