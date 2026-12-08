import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { features, listedFeatures } from '../app/utils/features.ts';

test('each feature of the comparison has its label in French and English', () => {
  for (const locale of ['fr', 'en']) {
    const read = (path: string) => JSON.parse(readFileSync(new URL(`${path}/${locale}.json`, import.meta.url), 'utf8'));
    // The settings layer holds the labels, the app keeps those it cites itself (#331).
    const app = read('../i18n/locales');
    const layer = read('../layers/settings/i18n/locales');
    for (const { group, features: listed } of listedFeatures(features)) {
      assert.ok(layer.settings.featureGroups[group], `${locale}: ${group}`);
      for (const feature of listed)
        assert.ok(layer.features[feature] ?? app.features[feature], `${locale}: ${feature}`);
    }
  }
});
