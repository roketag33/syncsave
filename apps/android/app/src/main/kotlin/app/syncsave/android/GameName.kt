package app.syncsave.android

import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract.Document
import java.io.FileNotFoundException

/** Names one game to the emulator that is about to open it. melonDS first opens
 *  an address to compare the file behind it with those of its own list, and
 *  then opens its own entry, with its own folder of saves. A game out of its
 *  list, it would open the address again to read it, and put its save in its
 *  private folder: an address of ours opens once, so melonDS opens nothing and
 *  says so. Android lets in only the application an address was given to. */
class GameName : ContentProvider() {
    override fun onCreate() = true

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw FileNotFoundException()
        return take(uri.pathSegments.firstOrNull()) ?: throw FileNotFoundException()
    }

    /** No size: melonDS would take for this game another one that has both. */
    override fun query(uri: Uri, columns: Array<out String>?, where: String?, args: Array<out String>?, order: String?): Cursor {
        val names = columns ?: arrayOf(Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME)
        return MatrixCursor(names, 1).apply {
            addRow(names.map { if (it == Document.COLUMN_DISPLAY_NAME || it == Document.COLUMN_DOCUMENT_ID) uri.lastPathSegment else null })
        }
    }

    override fun getType(uri: Uri) = "application/octet-stream"
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, where: String?, args: Array<out String>?) = 0
    override fun update(uri: Uri, values: ContentValues?, where: String?, args: Array<out String>?) = 0

    companion object {
        /** The game offered and its number, until it is opened: an address of
         *  before leads nowhere. */
        private var offered: Pair<String, ParcelFileDescriptor>? = null

        @Synchronized
        private fun take(number: String?): ParcelFileDescriptor? = offered?.takeIf { it.first == number }?.second?.also { offered = null }

        @Synchronized
        fun offer(context: Context, game: Ready, file: ParcelFileDescriptor): Uri {
            val number = System.nanoTime().toString()
            offered?.second?.close()
            offered = number to file.dup()
            return Uri.Builder().scheme("content").authority("${context.packageName}.game")
                .appendPath(number).appendPath(game.path.substringAfterLast('/')).build()
        }
    }
}
