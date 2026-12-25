import assert from 'node:assert/strict'
import { test } from 'node:test'
import { resolve } from 'node:path'
import { allowed, identify, javascript, withoutFile } from './licenses.mjs'

const texts = {
  MIT: 'Permission is hereby granted, free of charge, to any person obtaining a copy',
  ISC: 'Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted, provided that the above copyright notice and this permission notice appear in all copies.',
  '0BSD': 'Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted.\n\nTHE SOFTWARE IS PROVIDED "AS IS"',
  'Apache-2.0': '                                 Apache License\n                           Version 2.0, January 2004',
  'BSD-2-Clause': 'Redistribution and use in source and binary forms, with or without\nmodification, are permitted',
  'BSD-3-Clause': 'Redistribution and use in source and binary forms, with or without\nmodification... Neither the name of the\ncopyright holder',
  'MPL-2.0': 'Mozilla Public License Version 2.0',
  'OFL-1.1': 'This Font Software is licensed under the SIL Open Font License, Version 1.1.',
  Unlicense: 'This is free and unencumbered software released into the public domain.\n\nAnyone is free to copy, modify, publish',
}

test('identifies each allowed license by its text', () => {
  for (const [license, text] of Object.entries(texts)) {
    assert.equal(identify(text), license)
    assert.ok(allowed(license), license)
  }
})

test('refuses what it does not know or allow', () => {
  assert.equal(identify('GNU GENERAL PUBLIC LICENSE Version 3'), undefined)
  for (const license of [undefined, '', 'GPL-3.0', 'UNLICENSED', 'MIT AND GPL-3.0']) {
    assert.equal(allowed(license), false, String(license))
  }
})

test('lists the build tools whose code ships in the interface', () => {
  const shipped = javascript(resolve(import.meta.dirname, '..'))
  for (const name of ['react', 'tailwindcss', 'vite']) {
    const dependency = shipped.find((found) => found.name === name)
    assert.ok(dependency, name)
    assert.equal(identify(dependency.text), 'MIT', name)
  }
  assert.doesNotMatch(shipped.find((found) => found.name === 'vite').text, /bundled dependencies/i)
})

test('a public domain dependency with no license file says why it has none', () => {
  const shipped = javascript(resolve(import.meta.dirname, '..'))

  assert.match(shipped.find((found) => found.name === 'wouter').text, /no license file/)
  assert.equal(withoutFile('MIT'), '')
  assert.equal(withoutFile(undefined), '')
})
