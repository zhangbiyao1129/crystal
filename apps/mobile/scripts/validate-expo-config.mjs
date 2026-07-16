import config from "../app.json" with { type: "json" };

const expectedIdentifier = "com.aura.crystal";
const iosIdentifier = config.expo?.ios?.bundleIdentifier;
const androidIdentifier = config.expo?.android?.package;

if (iosIdentifier !== expectedIdentifier) {
  console.error(`expected ios.bundleIdentifier=${expectedIdentifier}, got ${iosIdentifier ?? "missing"}`);
  process.exit(1);
}

if (androidIdentifier !== expectedIdentifier) {
  console.error(`expected android.package=${expectedIdentifier}, got ${androidIdentifier ?? "missing"}`);
  process.exit(1);
}
