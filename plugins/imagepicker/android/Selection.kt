package dev.mygo

internal const val MAX_IMAGES = 9

// Multi-select may return only ClipData even for one photo. Older document
// pickers may exceed the limit. Let the web form reject that batch as a whole.
internal fun <T : Any> selectedImages(single: T?, count: Int, item: (Int) -> T?, readable: (T) -> Boolean): List<T> {
    val images = if (count > 0) List(count, item) else listOf(single)
    return images.filterNotNull().distinct().takeIf { it.all(readable) }.orEmpty()
}
