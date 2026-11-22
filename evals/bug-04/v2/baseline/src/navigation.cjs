// The number of selectable pages in a collection of the given length.
function pageCount(length, pageSize) {
  return Math.ceil(length / pageSize);
}

module.exports = { pageCount };
