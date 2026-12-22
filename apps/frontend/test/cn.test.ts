import assert from 'node:assert/strict';
import { test } from 'node:test';

import { cn } from '../src/lib/cn.ts';

test('keeps component classes and skips inactive states', () => {
    assert.equal(cn('quiz-btn quiz-choice', false), 'quiz-btn quiz-choice');
    assert.equal(cn('review-btn review-row', 'review-selected'), 'review-btn review-row review-selected');
});

test('merges conflicting utilities without removing focus styles', () => {
    assert.equal(cn('px-3 font-bold', false, 'px-4 focus:underline'), 'font-bold px-4 focus:underline');
});
