import { extendTailwindMerge } from 'tailwind-merge';

export const cn = extendTailwindMerge({
    extend: {
        classGroups: {
            'bg-image': ['bg-paper-gradient', 'bg-quiz-gradient', 'bg-action-gradient', 'bg-accent-gradient', 'bg-progress-gradient']
        }
    }
});
