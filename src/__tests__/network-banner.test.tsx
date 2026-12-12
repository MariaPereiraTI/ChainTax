import { render, screen } from '@testing-library/react-native';

import { NetworkBanner } from '@/components/network-banner';

test('says nothing on mainnet', async () => {
  await render(<NetworkBanner network="mainnet-beta" />);

  expect(screen.toJSON()).toBeNull();
});

test('labels a devnet page and says the amounts are test money', async () => {
  await render(<NetworkBanner network="devnet" />);

  expect(screen.getByText('Devnet')).toBeOnTheScreen();
  expect(screen.getByText(/test money/)).toBeOnTheScreen();
  expect(screen.getByText(/mainnet\s+prices of the same assets/)).toBeOnTheScreen();
});
