import { render, screen } from '@testing-library/react-native';

import { TimelineSkeleton } from '@/components/timeline-skeleton';

test('tells assistive technology what is loading and shows the same text', async () => {
  await render(<TimelineSkeleton text="Reading the wallet history…" />);

  expect(screen.getByLabelText('Reading the wallet history…')).toBeOnTheScreen();
  expect(screen.getByText('Reading the wallet history…')).toBeOnTheScreen();
});
