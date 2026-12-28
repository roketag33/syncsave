package app.syncsave.saf

import android.content.ContentProviderClient
import android.content.ContentResolver
import android.content.Context
import android.net.Uri
import android.os.DeadObjectException
import android.provider.DocumentsContract
import android.provider.DocumentsContract.Document
import app.syncsave.core.mobile.Documents
import app.syncsave.core.mobile.Listing
import java.io.IOException

/**
 * The driver of the Core over one folder the player authorised in the picker
 * of Android (story 10.1, AD-07). It decides nothing: it lists, opens,
 * creates, renames and deletes what the Core asks for, and never leaves a
 * document under another name than the one asked for.
 *
 * It holds an unstable client of the provider: with a stable one, Android
 * kills this process when the emulator that serves the folder dies. While it
 * holds one, the process of the emulator stays alive: close it once done.
 */
class SafDocuments(context: Context, private val tree: Uri) : Documents, AutoCloseable {

    private class Entry(val id: String, val name: String, val folder: Boolean, val size: Long, val modified: Long)

    /** The folder above was read and holds no such name (mobile.Documents). */
    private class Absent : IOException("absent: no such document")

    private class Failed(message: String, cause: Throwable? = null) :
        IOException("failed: $message", cause)

    private val resolver: ContentResolver = context.contentResolver
    private val authority: String = requireNotNull(tree.authority)
    private val rootId: String = DocumentsContract.getTreeDocumentId(tree)
    private var client: ContentProviderClient? = null

    /** Ids of the entries of the folders listed last, by path. */
    private val seen = HashMap<String, String>()

    /** Ids of the folders this driver created and nobody else writes in. */
    private val own = HashMap<String, String>()

    @Synchronized
    override fun list(path: String, into: Listing): Unit = guarded {
        val entries = children(folderId(path))
        forget(seen, path)
        for (e in entries) {
            seen[join(path, e.name)] = e.id
            into.add(e.name, e.folder, e.size, e.modified)
        }
    }

    @Synchronized
    override fun openRead(path: String): Int = guarded {
        val id = seen[path]
        if (id != null) {
            try {
                return@guarded open(id, "r")
            } catch (e: Exception) {
                if (isDead(e)) throw e
                seen.remove(path) // the id may be stale: look the name up
            }
        }
        val entry = entry(path)
        if (entry.folder) throw Failed("a folder cannot be opened")
        open(entry.id, "r")
    }

    @Synchronized
    override fun create(path: String): Int = guarded {
        val id = createExactly(path, MIME_BYTES)
        try {
            open(id, "w")
        } catch (e: Exception) {
            runCatching { erase(id) }
            throw e
        }
    }

    @Synchronized
    override fun createFolder(path: String): Unit = guarded {
        own[path] = createExactly(path, Document.MIME_TYPE_DIR)
    }

    @Synchronized
    override fun rename(from: String, to: String): Unit = guarded {
        val parent = folderId(parentOf(from))
        val before = children(parent)
        val (oldName, newName) = nameOf(from) to nameOf(to)
        val entry = before.find { it.name == oldName } ?: throw Absent()
        if (before.any { it.id != entry.id && it.name.equals(newName, ignoreCase = true) }) {
            throw Failed("the new name is in use")
        }
        for (cache in listOf(seen, own)) {
            forget(cache, from)
            forget(cache, to)
        }
        // The flags of a document do not tell: Eden renames folders without
        // announcing it.
        val renamed = DocumentsContract.renameDocument(wrapped(), documentUri(entry.id), newName)
            ?: throw Failed("the provider did not rename")
        val renamedId = DocumentsContract.getDocumentId(renamed)
        val after = children(parent)
        // The new name alone proves nothing: the emulator may have just taken
        // it, and the document be elsewhere. The id tells which one it is.
        if (after.any { it.name == newName && it.id == renamedId } && after.none { it.name == oldName }) {
            return@guarded
        }
        val known = before.map { it.id }.toSet() - entry.id
        val stray = after.find { it.id == renamedId && it.id !in known && it.name != oldName }
            ?: throw Failed("the provider did not rename")
        // The provider chose another name: give the old one back.
        DocumentsContract.renameDocument(wrapped(), documentUri(stray.id), oldName)
        if (children(parent).none { it.name == oldName }) {
            throw Failed("the provider chose another name and does not give the old one back")
        }
        throw Failed("the provider chose another name")
    }

    @Synchronized
    override fun delete(path: String): Unit = guarded {
        val id = seen[path] ?: entry(path).id
        if (id == rootId) throw Failed("the authorised folder is never deleted")
        erase(id)
        forget(seen, path)
        forget(own, path)
    }

    /** The same document has the same id in every tree of its provider. */
    @Synchronized
    override fun identify(path: String): String = guarded {
        authority + "|" + (seen[path] ?: entry(path).id)
    }

    /** Lets the provider go; a later call takes it again. */
    @Synchronized
    override fun close() {
        client?.close()
        client = null
    }

    /** Creates a document and returns its id, or deletes it when the provider
     *  gave it another name. */
    private fun createExactly(path: String, mime: String): String {
        val name = nameOf(path)
        val parentPath = parentOf(path)
        val parent = folderId(parentPath)
        val before = if (parentPath in own) emptyList() else children(parent)
        if (before.any { it.name.equals(name, ignoreCase = true) }) throw Failed("the name is in use")
        val uri = DocumentsContract.createDocument(wrapped(), documentUri(parent), mime, name)
            ?: throw Failed("the provider did not create the document")
        val id = DocumentsContract.getDocumentId(uri)
        if (before.any { it.id == id }) throw Failed("the provider returned an existing document")
        val given = single(id).name
        if (given != name) {
            erase(id)
            throw Failed("the provider chose another name")
        }
        return id
    }

    private fun erase(id: String) {
        if (!DocumentsContract.deleteDocument(wrapped(), documentUri(id))) {
            throw Failed("the provider did not delete the document")
        }
    }

    private fun open(id: String, mode: String): Int {
        val file = client().openFile(documentUri(id), mode) ?: throw Failed("the provider opened nothing")
        return file.detachFd()
    }

    /** The id of a folder, found from the root by listing: an absence is then
     *  established, and a stale id is never used to tell what a path holds. */
    private fun folderId(path: String): String {
        own[path]?.let { return it }
        if (path == "/") return rootId
        val e = entry(path)
        if (!e.folder) throw Failed("not a folder")
        return e.id
    }

    private fun entry(path: String): Entry {
        if (path == "/") return Entry(rootId, "/", true, 0, 0)
        return children(folderId(parentOf(path))).find { it.name == nameOf(path) } ?: throw Absent()
    }

    private fun children(id: String): List<Entry> =
        query(DocumentsContract.buildChildDocumentsUriUsingTree(tree, id))

    private fun single(id: String): Entry =
        query(documentUri(id)).singleOrNull() ?: throw Failed("the provider does not describe the document")

    private fun query(uri: Uri): List<Entry> {
        val cursor = client().query(uri, PROJECTION, null, null, null)
            ?: throw Failed("the provider listed nothing")
        return cursor.use { c ->
            val extras = c.extras
            // A listing still loading, or in error, must not pass for a folder
            // where files are missing.
            if (extras != null && (extras.getBoolean(DocumentsContract.EXTRA_LOADING) ||
                    extras.getString(DocumentsContract.EXTRA_ERROR) != null)
            ) {
                throw Failed("the listing is not complete")
            }
            val out = ArrayList<Entry>(c.count)
            while (c.moveToNext()) {
                out += Entry(
                    c.getString(0) ?: throw Failed("a document has no id"),
                    c.getString(1) ?: throw Failed("a document has no name"),
                    c.getString(2) == Document.MIME_TYPE_DIR,
                    if (c.isNull(3)) -1 else c.getLong(3),
                    if (c.isNull(4)) 0 else c.getLong(4),
                )
            }
            if (out.size != c.count) throw Failed("the listing was cut")
            out
        }
    }

    private fun documentUri(id: String): Uri = DocumentsContract.buildDocumentUriUsingTree(tree, id)

    private fun client(): ContentProviderClient =
        client ?: resolver.acquireUnstableContentProviderClient(authority)?.also { client = it }
            ?: throw Failed("the provider is not installed")

    private fun wrapped(): ContentResolver = ContentResolver.wrap(client())

    /** Turns any failure into one the Core understands. */
    private fun <T> guarded(run: () -> T): T = try {
        run()
    } catch (e: Exception) {
        if (isDead(e)) {
            // The provider died: the next call starts it again.
            client?.close()
            client = null
        }
        throw if (e is Absent || e is Failed) e else Failed(e.javaClass.simpleName, e)
    }

    private fun isDead(e: Throwable?): Boolean = generateSequence(e) { it.cause }.any { it is DeadObjectException }

    private companion object {
        /** Generic type: with it, a provider keeps the name as it is. */
        const val MIME_BYTES = "application/octet-stream"

        val PROJECTION = arrayOf(
            Document.COLUMN_DOCUMENT_ID,
            Document.COLUMN_DISPLAY_NAME,
            Document.COLUMN_MIME_TYPE,
            Document.COLUMN_SIZE,
            Document.COLUMN_LAST_MODIFIED,
        )

        fun nameOf(path: String) = path.substringAfterLast('/')
        fun parentOf(path: String) = path.substringBeforeLast('/').ifEmpty { "/" }
        fun join(path: String, name: String) = if (path == "/") "/$name" else "$path/$name"

        fun forget(cache: HashMap<String, String>, path: String) {
            val under = join(path, "")
            cache.keys.removeAll { it == path || it.startsWith(under) }
        }
    }
}
