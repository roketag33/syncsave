package app.syncsave.trial

import android.app.Activity
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.Bundle
import android.provider.DocumentsContract
import app.syncsave.core.mobiletest.Outside
import app.syncsave.core.mobiletest.Suite
import app.syncsave.saf.SafDocuments
import java.io.File

/** A folder the trial works in: a fake provider, or the shared storage. */
enum class Place(val authority: String, private val start: String) {
    FOLDERS("app.syncsave.fakes.folders", "root"),
    FILES("app.syncsave.fakes.files", "root"),
    NAMES("app.syncsave.fakes.names", "root"),
    SHARED("com.android.externalstorage.documents", "primary:SyncSaveTrial");

    /** Key of the fake in its Control provider. */
    val fake: String get() = authority.substringAfterLast('.')

    /** Where the picker opens: the emulators do not implement
     *  findDocumentPath, so only their root can be shown first. */
    val initial: Uri
        get() = if (this == SHARED) DocumentsContract.buildDocumentUri(authority, start)
        else DocumentsContract.buildRootUri(authority, start)

    /** The access that Android keeps for this folder, if any. */
    fun tree(context: Context): Uri? = context.contentResolver.persistedUriPermissions
        .find { it.uri.authority == authority && it.isReadPermission && it.isWritePermission }?.uri
}

/** Opens the picker of Android and keeps the access to the folder chosen. */
class PickActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState != null) return
        val place = Place.valueOf(requireNotNull(intent.getStringExtra("place")))
        startActivityForResult(
            Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).putExtra(DocumentsContract.EXTRA_INITIAL_URI, place.initial), 1,
        )
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        data?.data?.let {
            contentResolver.takePersistableUriPermission(
                it, Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
            )
        }
        finish()
    }
}

/** The suite of the Core over a place, or over private files when null. */
fun suite(context: Context, place: Place?, outside: Outside): Suite {
    val local = File(context.filesDir, "local-${place?.name ?: "none"}").apply { mkdirs() }
    if (place == null) {
        val root = File(context.filesDir, "saves").apply { mkdirs() }
        return Suite(null, root.path, local.path, outside)
    }
    val tree = requireNotNull(place.tree(context)) { "no access to $place" }
    return Suite(SafDocuments(context, tree), "/", local.path, outside)
}

/** Writes a save in a process of its own, which kills itself midway. */
class DyingWriter : ContentProvider() {
    override fun onCreate() = true

    override fun call(method: String, arg: String?, extras: Bundle?): Bundle {
        val place = Place.valueOf(requireNotNull(arg))
        val event = requireNotNull(extras).getLong("event")
        suite(requireNotNull(context), place) { _, _ -> }.newCut(method).writeAndDie(event)
        return Bundle() // the event never came: the write is whole
    }

    override fun query(uri: Uri, p: Array<out String>?, s: String?, a: Array<out String>?, o: String?): Cursor? = null
    override fun getType(uri: Uri): String? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, s: String?, a: Array<out String>?) = 0
    override fun update(uri: Uri, v: ContentValues?, s: String?, a: Array<out String>?) = 0
}
