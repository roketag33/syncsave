// Rollup configuration of the Decky plugin: the default Decky configuration
// (@decky/rollup). The messages come from the shared catalogue i18n/ at the
// root of the repository (AD-22); @rollup/plugin-json bundles them into
// dist/index.js like any other imported JSON file.
import deckyPlugin from '@decky/rollup';

export default deckyPlugin({}, '.');
