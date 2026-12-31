package app.syncsave.fakes

import android.app.Activity
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.net.Uri
import android.os.Bundle
import java.io.File
import java.util.Collections

/** The emulator itself: an activity that does nothing. */
class GameActivity : Activity()

/** What the tests ask of one fake provider, and what it saw. */
class Behaviour {
    /** Names opened, by any mode, since the last reset. */
    val opened: MutableList<String> = Collections.synchronizedList(ArrayList())

    /** Names created, renamed, deleted or opened to be written. */
    val changed: MutableList<String> = Collections.synchronizedList(ArrayList())

    /** The next creation or renaming first finds its name taken. */
    @Volatile var collide = false

    /** Renaming is not implemented, as in RetroArch before October 2025. */
    @Volatile var noRename = false

    /** Renaming reports a success and does nothing. */
    @Volatile var lie = false

    /** RetroArch from Google Play shows two roots, another build one. */
    @Volatile var twoRoots = false
}

object Fakes {
    val behaviours = mapOf("folders" to Behaviour(), "files" to Behaviour(), "names" to Behaviour())

    fun folder(context: Context, key: String): File = File(context.filesDir, "fake-$key").apply { mkdirs() }

    /** Takes a name just before the provider uses it, as the emulator could. */
    fun collideOnce(key: String, target: File) {
        val b = behaviours.getValue(key)
        if (b.collide) {
            b.collide = false
            target.writeText("written by the emulator")
        }
    }
}

/** Acts as the emulator that owns the files, outside the documents provider. */
class Control : ContentProvider() {
    override fun onCreate() = true

    override fun call(method: String, arg: String?, extras: Bundle?): Bundle {
        val key = requireNotNull(arg)
        val b = Fakes.behaviours.getValue(key)
        val root = Fakes.folder(requireNotNull(context), key)
        val out = Bundle()
        when (method) {
            "reset" -> {
                root.deleteRecursively()
                root.mkdirs()
                b.opened.clear()
                b.changed.clear()
                b.collide = false
                b.noRename = false
                b.lie = false
                b.twoRoots = false
            }
            "write" -> {
                val file = File(root, requireNotNull(extras).getString("path")!!)
                file.parentFile!!.mkdirs()
                file.writeBytes(extras.getByteArray("data")!!)
            }
            "read" -> out.putByteArray("data", File(root, requireNotNull(extras).getString("path")!!).readBytes())
            "collide" -> b.collide = true
            "noRename" -> b.noRename = true
            "lie" -> b.lie = true
            "twoRoots" -> b.twoRoots = true
            "opened" -> out.putStringArrayList("names", ArrayList(b.opened))
            "changed" -> out.putStringArrayList("names", ArrayList(b.changed))
            "names" -> out.putStringArrayList(
                "names",
                ArrayList(root.walkTopDown().filter { it != root }.map { it.toRelativeString(root) }.sorted().toList()),
            )
            else -> throw IllegalArgumentException(method)
        }
        return out
    }

    override fun query(uri: Uri, p: Array<out String>?, s: String?, a: Array<out String>?, o: String?): Cursor? = null
    override fun getType(uri: Uri): String? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, s: String?, a: Array<out String>?) = 0
    override fun update(uri: Uri, v: ContentValues?, s: String?, a: Array<out String>?) = 0
}
