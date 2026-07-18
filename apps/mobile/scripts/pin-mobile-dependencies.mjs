import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const packagePath = path.join(root, 'package.json');
const lockPath = path.join(root, 'package-lock.json');
const packageJson = JSON.parse(fs.readFileSync(packagePath, 'utf8'));
const packageLock = JSON.parse(fs.readFileSync(lockPath, 'utf8'));
const packageNames = process.argv.slice(2);

if (packageNames.length === 0) {
  packageNames.push('@clerk/clerk-expo', 'expo-secure-store');
}

for (const packageName of packageNames) {
  const lockEntry = packageLock.packages?.[`node_modules/${packageName}`];
  const version = lockEntry?.version;
  if (!version) {
    throw new Error(`missing resolved version for ${packageName}`);
  }

  if (packageJson.dependencies?.[packageName] !== undefined) {
    packageJson.dependencies[packageName] = version;
  } else if (packageJson.devDependencies?.[packageName] !== undefined) {
    packageJson.devDependencies[packageName] = version;
  } else {
    throw new Error(`${packageName} is not declared in package.json`);
  }

  if (packageLock.packages[''].dependencies?.[packageName] !== undefined) {
    packageLock.packages[''].dependencies[packageName] = version;
  } else if (packageLock.packages[''].devDependencies?.[packageName] !== undefined) {
    packageLock.packages[''].devDependencies[packageName] = version;
  }
}

fs.writeFileSync(packagePath, `${JSON.stringify(packageJson, null, 2)}\n`);
fs.writeFileSync(lockPath, `${JSON.stringify(packageLock, null, 2)}\n`);
console.log(`pinned ${packageNames.join(', ')}`);
