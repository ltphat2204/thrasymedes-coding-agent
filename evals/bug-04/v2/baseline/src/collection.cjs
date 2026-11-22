const { pageCount } = require('./navigation.cjs');
const { pageWindow } = require('./window.cjs');

// Return a page in collection order. Page numbers start at 1; page and
// pageSize are positive integers. Pages past the end return an empty array.
function paginate(items, page, pageSize) {
  if (page > pageCount(items.length, pageSize)) return [];
  return pageWindow(items, page, pageSize);
}

module.exports = { paginate };
