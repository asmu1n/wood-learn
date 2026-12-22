import type { Question } from './types';

export function optionLabels(ids: string[], question?: Question) {
    return ids
        .map((id) => {
            const option = question?.options.find((entry) => entry.id === id);
            return option ? `${id}. ${option.text}` : id;
        })
        .join('、');
}
