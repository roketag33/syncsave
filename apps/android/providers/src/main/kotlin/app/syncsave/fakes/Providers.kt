package app.syncsave.fakes

import android.database.Cursor
import android.database.MatrixCursor
import android.os.CancellationSignal
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract.Document
import android.provider.DocumentsContract.Root
import android.provider.DocumentsProvider
import android.webkit.MimeTypeMap
import java.io.File
import java.io.FileNotFoundException

/**
 * What the three fakes share: a folder of private files, whose document ids
 * are paths. Each one then follows the behaviour of the public code of an
 * emulator, read on 2026-12-22 (epic, section Spike documentaire); none of
 * that code is copied here.
 */
abstract class FakeProvider(private val key: String) : DocumentsProvider() {
    protected val behaviour get() = Fakes.behaviours.getValue(key)
    protected val base: File get() = Fakes.folder(requireNotNull(context), key)

    override fun onCreate() = true

    protected abstract fun flags(file: File): Int

    /** The file a document of that name is created as. */
    protected abstract fun created(folder: File, name: String): File

    /** The file a document of that name is renamed to. */
    protected abstract fun renamed(folder: File, name: String): File

    protected open fun erase(file: File) = file.deleteRecursively()

    /** Id of the root, and of its folder. */
    protected open val root = ROOT
    protected open val rootFolder get() = root

    protected fun idOf(file: File): String = if (file == base) rootFolder else root + "/" + file.toRelativeString(base)

    protected fun fileOf(id: String): File {
        val file = if (id == rootFolder) base else File(base, id.removePrefix("$root/"))
        if (!file.exists()) throw FileNotFoundException("no document $id")
        return file
    }

    protected open val title get() = "Fake $key"

    override fun queryRoots(projection: Array<out String>?): Cursor {
        val c = MatrixCursor(ROOT_COLUMNS)
        c.addRow(arrayOf<Any>(root, rootFolder, title, Root.FLAG_SUPPORTS_CREATE or Root.FLAG_SUPPORTS_IS_CHILD, android.R.drawable.ic_menu_save))
        if (behaviour.twoRoots) {
            val user = File(base, "user").apply { mkdirs() }
            c.addRow(arrayOf<Any>("user", idOf(user), "Fake $key user", Root.FLAG_SUPPORTS_CREATE or Root.FLAG_SUPPORTS_IS_CHILD, android.R.drawable.ic_menu_save))
        }
        return c
    }

    private fun describe(c: MatrixCursor, file: File) {
        val row = c.newRow()
        for (column in c.columnNames) {
            row.add(
                column,
                when (column) {
                    Document.COLUMN_DOCUMENT_ID -> idOf(file)
                    Document.COLUMN_DISPLAY_NAME -> file.name
                    Document.COLUMN_MIME_TYPE -> mimeOf(file)
                    Document.COLUMN_SIZE -> file.length()
                    Document.COLUMN_LAST_MODIFIED -> file.lastModified()
                    Document.COLUMN_FLAGS -> flags(file)
                    else -> null
                },
            )
        }
    }

    private fun mimeOf(file: File): String =
        if (file.isDirectory) Document.MIME_TYPE_DIR
        else MimeTypeMap.getSingleton().getMimeTypeFromExtension(file.extension) ?: "application/octet-stream"

    override fun queryDocument(documentId: String, projection: Array<out String>?): Cursor =
        MatrixCursor(projection ?: COLUMNS).also { describe(it, fileOf(documentId)) }

    override fun queryChildDocuments(parentDocumentId: String, projection: Array<out String>?, sortOrder: String?): Cursor {
        val c = MatrixCursor(projection ?: COLUMNS)
        for (f in requireNotNull(fileOf(parentDocumentId).listFiles())) describe(c, f)
        return c
    }

    override fun isChildDocument(parentDocumentId: String, documentId: String) = documentId.startsWith(parentDocumentId)

    override fun openDocument(documentId: String, mode: String, signal: CancellationSignal?): ParcelFileDescriptor {
        val file = fileOf(documentId)
        behaviour.opened += file.toRelativeString(base)
        if (mode != "r") behaviour.changed += file.toRelativeString(base)
        return ParcelFileDescriptor.open(file, ParcelFileDescriptor.parseMode(mode))
    }

    override fun createDocument(parentDocumentId: String, mimeType: String, displayName: String): String {
        val folder = fileOf(parentDocumentId)
        Fakes.collideOnce(key, File(folder, displayName))
        behaviour.changed += displayName
        val file = created(folder, displayName)
        val ok = if (mimeType == Document.MIME_TYPE_DIR) file.mkdir() else file.createNewFile()
        if (!ok) throw FileNotFoundException("not created")
        return idOf(file)
    }

    override fun renameDocument(documentId: String, displayName: String): String {
        if (behaviour.noRename) return super.renameDocument(documentId, displayName)
        val source = fileOf(documentId)
        val folder = requireNotNull(source.parentFile)
        behaviour.changed += displayName
        Fakes.collideOnce(key, File(folder, displayName))
        val target = renamed(folder, displayName)
        if (behaviour.lie) return idOf(target)
        if (!source.renameTo(target)) throw FileNotFoundException("not renamed")
        return idOf(target)
    }

    override fun deleteDocument(documentId: String) {
        behaviour.changed += documentId
        if (!erase(fileOf(documentId))) throw FileNotFoundException("not deleted")
    }

    private companion object {
        const val ROOT = "root"
        val ROOT_COLUMNS = arrayOf(Root.COLUMN_ROOT_ID, Root.COLUMN_DOCUMENT_ID, Root.COLUMN_TITLE, Root.COLUMN_FLAGS, Root.COLUMN_ICON)
        val COLUMNS = arrayOf(
            Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME, Document.COLUMN_MIME_TYPE,
            Document.COLUMN_SIZE, Document.COLUMN_LAST_MODIFIED, Document.COLUMN_FLAGS,
        )
    }
}

private const val WRITABLE_FOLDER = Document.FLAG_DIR_SUPPORTS_CREATE
private const val WRITABLE_FILE = Document.FLAG_SUPPORTS_WRITE or Document.FLAG_SUPPORTS_DELETE or Document.FLAG_SUPPORTS_RENAME

/** The first free name among name, "name (1)", "name (2)"... from first on. */
private fun suffixed(folder: File, name: String, first: Int): File {
    var file = File(folder, name)
    var n = first
    while (file.exists()) file = File(folder, "$name (${n++})")
    return file
}

/**
 * A, like Eden: folders without any flag to rename or delete them, although
 * renaming works; a folder that is not empty is not deleted; a renaming
 * silently replaces a file of that name.
 */
open class WholeFolders : FakeProvider("folders") {
    override fun flags(file: File) = if (file.isDirectory) WRITABLE_FOLDER else WRITABLE_FILE
    override fun created(folder: File, name: String) = suffixed(folder, name, 1)
    override fun renamed(folder: File, name: String) = File(folder, name)
    override fun erase(file: File) = file.delete()
}

/**
 * B, like RetroArch: one root or two; a name in use gets the suffix " (2)"
 * at the creation; a renaming silently replaces a file of that name.
 */
open class OneFilePerGame : FakeProvider("files") {
    override fun flags(file: File) =
        (if (file.isDirectory) WRITABLE_FOLDER else WRITABLE_FILE) or
            Document.FLAG_SUPPORTS_RENAME or Document.FLAG_SUPPORTS_DELETE or Document.FLAG_SUPPORTS_MOVE
    override fun created(folder: File, name: String) = suffixed(folder, name, 2)
    override fun renamed(folder: File, name: String) = File(folder, name)
}

/**
 * C, like Dolphin: a creation or a renaming onto a name in use takes a free
 * name instead, "save.1.dat" for "save.dat".
 */
class OtherNames : FakeProvider("names") {
    override fun flags(file: File) =
        (if (file.isDirectory) WRITABLE_FOLDER else WRITABLE_FILE) or Document.FLAG_SUPPORTS_RENAME or Document.FLAG_SUPPORTS_DELETE
    override fun created(folder: File, name: String) = free(folder, name)
    override fun renamed(folder: File, name: String) = free(folder, name)

    private fun free(folder: File, name: String): File {
        var file = File(folder, name)
        var n = 1
        while (file.exists()) file = File(folder, "${name.substringBeforeLast('.')}.${n++}.${name.substringAfterLast('.')}")
        return file
    }
}
