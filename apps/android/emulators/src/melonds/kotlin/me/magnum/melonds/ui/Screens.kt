package me.magnum.melonds.ui

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.widget.TextView

// The screens the fake melonDS shows: nothing of melonDS but their names.

/** Opens another of its screens when a test asks: "open" is its class. It shows
 *  its name, then the path and the address of the game it was given. */
abstract class Fake : Activity() {
    private fun show(asked: Intent) = setContentView(TextView(this).apply {
        setPadding(40, 200, 40, 40)
        text = listOf(this@Fake.javaClass.simpleName, asked.getStringExtra("PATH").orEmpty(), asked.dataString ?: "no address").joinToString("\n")
    })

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
