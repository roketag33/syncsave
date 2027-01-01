package app.syncsave.android

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.util.LruCache
import java.util.concurrent.Executors

/** The pictures of the games, as the Core keeps them: read one at a time beside
 *  the screen, which never waits for one. load gives a PNG by its id, null when
 *  there is none. */
class Pictures(private val load: (String) -> ByteArray?) {
    private val main = Handler(Looper.getMainLooper())
    private val reader = Executors.newSingleThreadExecutor { work ->
        Thread({
            Process.setThreadPriority(Process.THREAD_PRIORITY_BACKGROUND)
            work.run()
        }, "pictures")
    }
    private val kept = object : LruCache<String, Bitmap>(ROOM) {
        override fun sizeOf(key: String, value: Bitmap) = value.allocationByteCount
    }

    /** Who waits for a picture, and the ones that cannot be read. */
    private val waiting = HashMap<String, MutableSet<() -> Unit>>()
    private val none = HashSet<String>()

    /** The width of each for a height of one, once seen: a box keeps its size
     *  when it comes back. */
    private val ratios = HashMap<String, Double>()

    fun ratio(id: String): Double? = ratios[id]
    fun failed(id: String) = id in none

    /** What is still to be read, the first asked first. */
    private val queue = LinkedHashSet<String>()

    /** The picture, or null and it is read: come then runs on the main thread. */
    fun get(id: String, come: () -> Unit): Bitmap? {
        kept.get(id)?.let { return it }
        if (id in none) return null
        waiting[id]?.let { others ->
            others += come
            return null
        }
        waiting[id] = mutableSetOf(come)
        synchronized(queue) { queue += id }
        reader.execute(::read)
        return null
    }

    private fun read() {
        val id = synchronized(queue) { queue.firstOrNull()?.also(queue::remove) } ?: return
        val bitmap = runCatching { load(id)?.let { BitmapFactory.decodeByteArray(it, 0, it.size) } }.getOrNull()
        bitmap?.setHasMipMap(true)
        main.post {
            if (bitmap == null) none += id
            else {
                ratios[id] = bitmap.width.toDouble() / bitmap.height
                kept.put(id, bitmap)
            }
            waiting.remove(id)?.forEach { it() }
        }
    }

    /** The game is far from the screen now: its picture is not read for it. */
    fun leave(id: String, come: () -> Unit) {
        val others = waiting[id] ?: return
        others -= come
        if (others.isNotEmpty()) return
        waiting.remove(id)
        synchronized(queue) { queue -= id }
    }

    private companion object {
        /** About thirty covers. */
        const val ROOM = 24 shl 20
    }
}
