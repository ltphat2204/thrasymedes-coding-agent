// Return a page of items in order. Page numbers start at 1 and both page
// and pageSize are positive integers. Pages past the end return an empty array.
function paginate(items, page, pageSize) {
  const offset = (page - 1) * pageSize;
  const start = Math.max(0, offset - 1);
  return items.slice(start, start + pageSize);
}

module.exports = { paginate };
