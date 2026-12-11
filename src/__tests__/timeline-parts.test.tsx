import { render, screen } from '@testing-library/react-native';

import { UnreadableNote } from '@/components/timeline-parts';

test('says nothing when every transaction could be read', async () => {
  await render(<UnreadableNote count={0} />);

  expect(screen.toJSON()).toBeNull();
});

test('warns about one unreadable transaction in the singular', async () => {
  await render(<UnreadableNote count={1} />);

  expect(screen.getByText(/1 transaction could not be read/)).toBeOnTheScreen();
  expect(screen.getByText(/It is not shown and not counted/)).toBeOnTheScreen();
});

test('warns about several unreadable transactions in the plural', async () => {
  await render(<UnreadableNote count={3} />);

  expect(screen.getByText(/3 transactions could not be read/)).toBeOnTheScreen();
  expect(screen.getByText(/They are not shown and not counted/)).toBeOnTheScreen();
});
