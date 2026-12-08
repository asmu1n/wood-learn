import assert from 'node:assert/strict';
import { test } from 'node:test';

import { cn } from '../src/lib/cn.ts';

test('merges gradient utilities independently of background colors', () => {
    assert.equal(cn('bg-paper-gradient bg-surface', 'bg-quiz-gradient bg-accent-soft'), 'bg-quiz-gradient bg-accent-soft');
    assert.equal(cn('bg-accent bg-action-gradient', false), 'bg-accent bg-action-gradient');
});

test('merges component overrides and keeps state-specific utilities', () => {
    assert.equal(cn('px-3 text-sm text-muted', false, 'px-4 text-danger disabled:opacity-55'), 'text-sm px-4 text-danger disabled:opacity-55');
});
