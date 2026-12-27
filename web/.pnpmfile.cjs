// openapi-typescript needs the JavaScript API of TypeScript 5, which
// TypeScript 7 no longer has: it gets its own copy.
module.exports = {
  hooks: {
    readPackage(pkg) {
      if (pkg.name === "openapi-typescript") {
        delete pkg.peerDependencies.typescript;
        pkg.dependencies.typescript = "5.9.3";
      }
      return pkg;
    },
  },
};
