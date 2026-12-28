package dev.mygo

// JVM test. Run with android/Selection.kt, without Android SDK or device access.
fun main() {
    fun pick(single: String?, vararg clip: String?) =
        selectedImages(single, clip.size, { clip[it] }) { it != "denied" }

    check(pick(null).isEmpty())
    check(pick("single") == listOf("single"))
    check(pick(null, "only") == listOf("only"))
    check(pick("first", "first", "last", "first") == listOf("first", "last"))
    check(pick(null, "first", "denied").isEmpty())
    val nine = (1..9).map { "photo-$it" }
    check(MAX_IMAGES == nine.size)
    check(pick(null, *nine.toTypedArray()) == nine)
    // ACTION_OPEN_DOCUMENT ignores the picker limit. The form needs all ten to show its error.
    check(pick(null, *nine.toTypedArray(), "extra") == nine + "extra")
}
