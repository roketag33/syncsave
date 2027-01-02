package me.magnum.melonds.ui

import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.system.Os
import android.widget.TextView

// The screens the fake melonDS shows: nothing of melonDS but their names.

/** Opens another of its screens when a test asks: "open" is its class. It shows
 *  its name, then the path of the game it was given and the file behind its address. */
abstract class Fake : Activity() {
    private fun show(asked: Intent) = setContentView(TextView(this).apply {
        setPadding(40, 200, 40, 40)
        text = listOf(this@Fake.javaClass.simpleName, asked.getStringExtra("PATH") ?: "no path", asked.data?.let(::behind) ?: "no address").joinToString("\n")
    })

    /** The file behind an address, as melonDS looks at it, and whether it could
     *  read it. */
    private fun behind(address: Uri): String = runCatching {
        contentResolver.openFileDescriptor(address, "r")!!.use { Os.readlink("/proc/self/fd/${it.fd}") }
    }.getOrElse { "nothing" } + if (runCatching { contentResolver.openInputStream(address)!!.use { it.read() } }.isSuccess) ", read" else ", not read"

    private fun open(asked: Intent) {
        val name = asked.getStringExtra("open") ?: return
        startActivity(Intent().setClassName(packageName, "me.magnum.melonds.ui.$name"))
    }

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        show(intent)
        if (saved == null) open(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        show(intent)
        open(intent)
    }
}
