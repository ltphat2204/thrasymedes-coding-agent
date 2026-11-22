function pageWindow(items, page, pageSize) {
  const offset = (page - 1) * pageSize;
  const start = Math.max(0, offset - 1);
  return items.slice(start, start + pageSize);
}

module.exports = { pageWindow };
